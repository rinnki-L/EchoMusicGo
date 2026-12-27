package services

// 音效广场编排：把 api 层的 effects_artist / effects_brand /
// effects_brand_detail / effects_match / get_model 组合给 UI 的音效广场页用，
// 并负责音效文件的本地下载与文件管理。
//
// 五个目录端点都是公开数据（effects_* 走 effects_catalog 的 clear_defaults
// 传输；get_model 走普通网关），不需要登录态；anonymous 设备身份即可。
//
// 依赖方向：services → api/effects_* + api/audioeffect + apiutil + store，不碰 ui。
// 下载只落盘、不接入播放器 DSP（卷积/VPF 应用见 track 报告的评估结论）。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"probe/api/audioeffect"
	"probe/api/effects_artist"
	"probe/api/effects_brand"
	"probe/api/effects_brand_detail"
	"probe/api/effects_match"
	"probe/api/get_model"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// EffectsClient 是音效目录需要的传输能力：普通请求 + 清空默认值。
// apiutil.Client 天然满足。
type EffectsClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// EffectFetcher 下载一个音效资源 URL 的全部字节。注入以便测试不碰网络。
type EffectFetcher func(ctx context.Context, url string) ([]byte, error)

// EffectsService 是音效目录与音效文件的编排入口。零值不可用，必须用 NewEffects。
type EffectsService struct {
	st     *store.Store
	client EffectsClient
	fetch  EffectFetcher
	now    func() time.Time
	mu     sync.Mutex // 串行化 index.json 的读改写
}

// NewEffects 构造音效服务。fetch 供下载使用；为 nil 时下载返回 unsupported。
func NewEffects(st *store.Store, client EffectsClient, fetch EffectFetcher) *EffectsService {
	return &EffectsService{st: st, client: client, fetch: fetch, now: time.Now}
}

func (s *EffectsService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Artist 拉「音效师」目录一页（effects_artist）。
func (s *EffectsService) Artist(ctx context.Context, page, pageSize uint32) (domain.Page[audioeffect.Effect], error) {
	if err := s.ready(); err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	return effects_artist.Execute(ctx, s.client, identity, effects_artist.Query{Page: page, PageSize: pageSize})
}

// Brand 拉耳机品牌一页（effects_brand）。
func (s *EffectsService) Brand(ctx context.Context, page, pageSize uint32) (domain.Page[effects_brand.Brand], error) {
	if err := s.ready(); err != nil {
		return domain.Page[effects_brand.Brand]{}, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return domain.Page[effects_brand.Brand]{}, err
	}
	return effects_brand.Execute(ctx, s.client, identity, effects_brand.Query{Page: page, PageSize: pageSize})
}

// BrandModels 拉某个品牌的耳机型号一页（effects_brand_detail）。
func (s *EffectsService) BrandModels(ctx context.Context, brandID uint64, page, pageSize uint32) (domain.Page[audioeffect.Effect], error) {
	if err := s.ready(); err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	return effects_brand_detail.Execute(ctx, s.client, identity, effects_brand_detail.Query{Page: page, PageSize: pageSize, BrandID: brandID})
}

// Match 返回当前设备推荐的耳机音效（effects_match）；无推荐时 nil。
func (s *EffectsService) Match(ctx context.Context) (*audioeffect.Effect, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return effects_match.Execute(ctx, s.client, identity)
}

// Market 拉「音效市场」一页（get_model）。sort 取 2/3/4（推荐/最热/最新）。
func (s *EffectsService) Market(ctx context.Context, page, pageSize, sort uint32) (domain.Page[audioeffect.Effect], error) {
	if err := s.ready(); err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	return get_model.Execute(ctx, s.client, identity, get_model.Query{Page: page, PageSize: pageSize, Sort: sort})
}

// ---------------- 音效文件下载与文件管理 ----------------

// EffectFile 是已下载音效的本地记录（index.json 的一项）。
type EffectFile struct {
	ID           uint64 `json:"id"`
	Name         string `json:"name"`
	Source       string `json:"source"`
	Author       string `json:"author"`
	SoundPath    string `json:"sound_path,omitempty"`
	VPFPath      string `json:"vpf_path,omitempty"`
	SizeBytes    int64  `json:"size_bytes"`
	DownloadedAt string `json:"downloaded_at"`
}

// EffectDownloadRequest 是下载需要的音效身份与资源 URL（UI 从 Effect 映射而来）。
type EffectDownloadRequest struct {
	ID        uint64
	Name      string
	Source    string
	Author    string
	SoundURLs []string
	VPFURLs   []string
}

func (s *EffectsService) downloadDir() string {
	return filepath.Join(s.st.Dir(), "effects", "downloads")
}

func (s *EffectsService) indexPath() string {
	return filepath.Join(s.st.Dir(), "effects", "index.json")
}

// Download 下载音效文件到本地并登记到 index.json。只下载第一个可用的
// sound（IR，落 .irs）与 vpf（落 .vpf）。返回落盘后的记录。
func (s *EffectsService) Download(ctx context.Context, req EffectDownloadRequest) (EffectFile, error) {
	if err := s.ready(); err != nil {
		return EffectFile{}, err
	}
	if s.fetch == nil {
		return EffectFile{}, apierr.New(apierr.KindUnsupported, "当前环境不支持下载音效文件")
	}
	if req.ID == 0 {
		return EffectFile{}, apierr.New(apierr.KindInput, "音效 ID 无效")
	}
	if len(req.SoundURLs) == 0 && len(req.VPFURLs) == 0 {
		return EffectFile{}, apierr.New(apierr.KindInput, "该音效没有可下载的资源")
	}
	stem := effectFileStem(req.ID, req.Name)
	dir := s.downloadDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return EffectFile{}, apierr.New(apierr.KindInternal, "无法创建音效目录")
	}
	rec := EffectFile{ID: req.ID, Name: req.Name, Source: req.Source, Author: req.Author, DownloadedAt: s.now().UTC().Format(time.RFC3339)}
	var total int64
	if len(req.SoundURLs) > 0 {
		path := filepath.Join(dir, stem+".irs")
		n, err := s.fetchToFile(ctx, req.SoundURLs[0], path)
		if err != nil {
			return EffectFile{}, err
		}
		rec.SoundPath, total = path, total+n
	}
	if len(req.VPFURLs) > 0 {
		path := filepath.Join(dir, stem+".vpf")
		n, err := s.fetchToFile(ctx, req.VPFURLs[0], path)
		if err != nil {
			return EffectFile{}, err
		}
		rec.VPFPath, total = path, total+n
	}
	rec.SizeBytes = total

	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.readIndexLocked()
	if err != nil {
		return EffectFile{}, err
	}
	// 同 ID 覆盖：先删旧文件再追加新记录。
	for _, old := range index {
		if old.ID == req.ID {
			s.removeFiles(old)
		}
	}
	replaced := make([]EffectFile, 0, len(index)+1)
	for _, e := range index {
		if e.ID != req.ID {
			replaced = append(replaced, e)
		}
	}
	replaced = append(replaced, rec)
	if err := s.writeIndexLocked(replaced); err != nil {
		return EffectFile{}, err
	}
	return rec, nil
}

// Downloaded 返回已下载音效（按下载时间倒序）。
func (s *EffectsService) Downloaded() ([]EffectFile, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.readIndexLocked()
	if err != nil {
		return nil, err
	}
	sort.Slice(index, func(i, j int) bool { return index[i].DownloadedAt > index[j].DownloadedAt })
	return index, nil
}

// Delete 删除一个已下载音效（按 ID）及其文件。
func (s *EffectsService) Delete(id uint64) error {
	if err := s.ready(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index, err := s.readIndexLocked()
	if err != nil {
		return err
	}
	kept := make([]EffectFile, 0, len(index))
	for _, e := range index {
		if e.ID == id {
			s.removeFiles(e)
			continue
		}
		kept = append(kept, e)
	}
	return s.writeIndexLocked(kept)
}

func (s *EffectsService) fetchToFile(ctx context.Context, rawURL, path string) (int64, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return 0, apierr.New(apierr.KindInput, "音效资源地址无效")
	}
	data, err := s.fetch(ctx, rawURL)
	if err != nil {
		return 0, apierr.Coerce(err)
	}
	if len(data) == 0 {
		return 0, apierr.New(apierr.KindDecode, "音效资源为空")
	}
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return 0, apierr.New(apierr.KindInternal, "写入音效文件失败")
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return 0, apierr.New(apierr.KindInternal, "保存音效文件失败")
	}
	return int64(len(data)), nil
}

func (s *EffectsService) removeFiles(e EffectFile) {
	if e.SoundPath != "" {
		_ = os.Remove(e.SoundPath)
	}
	if e.VPFPath != "" {
		_ = os.Remove(e.VPFPath)
	}
}

func (s *EffectsService) readIndexLocked() ([]EffectFile, error) {
	data, err := os.ReadFile(s.indexPath())
	if err != nil {
		if os.IsNotExist(err) {
			return []EffectFile{}, nil
		}
		return nil, apierr.New(apierr.KindInternal, "读取音效索引失败")
	}
	var index []EffectFile
	if len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, &index); err != nil {
			return nil, apierr.New(apierr.KindDecode, "音效索引损坏")
		}
	}
	return index, nil
}

func (s *EffectsService) writeIndexLocked(index []EffectFile) error {
	if err := os.MkdirAll(filepath.Dir(s.indexPath()), 0o700); err != nil {
		return apierr.New(apierr.KindInternal, "无法创建音效目录")
	}
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return apierr.New(apierr.KindInternal, "编码音效索引失败")
	}
	tmp := s.indexPath() + ".part"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return apierr.New(apierr.KindInternal, "写入音效索引失败")
	}
	if err := os.Rename(tmp, s.indexPath()); err != nil {
		_ = os.Remove(tmp)
		return apierr.New(apierr.KindInternal, "保存音效索引失败")
	}
	return nil
}

// effectFileStem 生成安全文件名前缀：`<id>-<sanitized name>`，剔除路径分隔符
// 与控制字符，避免目录穿越。
func effectFileStem(id uint64, name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	clean := strings.Trim(b.String(), "_")
	if clean == "" {
		clean = "effect"
	}
	if len(clean) > 40 {
		clean = clean[:40]
	}
	return fmt.Sprintf("%d-%s", id, clean)
}

// maxEffectFileBytes 限制单个音效资源下载大小，避免异常响应吃满内存/磁盘。
const maxEffectFileBytes = 64 << 20 // 64 MiB

// HTTPEffectFetcher 返回基于 HTTP GET 的默认资源下载器。hc 为 nil 时用带
// 超时的默认 client。只接受 http/https，坏地址/超限/非 200 都返回安全的
// apierr（不含 URL/凭证）。
func HTTPEffectFetcher(hc *http.Client) EffectFetcher {
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	return func(ctx context.Context, rawURL string) ([]byte, error) {
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, apierr.New(apierr.KindInput, "音效资源地址无效")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, apierr.New(apierr.KindInput, "音效资源地址无效")
		}
		resp, err := hc.Do(req)
		if err != nil {
			return nil, apierr.Coerce(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, apierr.New(apierr.KindHTTP, "下载音效资源失败")
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxEffectFileBytes+1))
		if err != nil {
			return nil, apierr.New(apierr.KindTransport, "读取音效资源失败")
		}
		if len(data) > maxEffectFileBytes {
			return nil, apierr.ResourceLimit()
		}
		return data, nil
	}
}
