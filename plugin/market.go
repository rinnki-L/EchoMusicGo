package plugin

// 插件市场：读取 EchoMusicNext 官方插件索引 echo-plugins.json，补齐各插件
// manifest 信息与公开热度统计。只有包含本应用兼容 plugin.json（schema 1）
// 的插件可安装；EchoMusicNext 的 QML/JS（.echomod）插件会如实标记为不兼容，
// 不伪造运行能力。
//
// 网络入口全部可注入，测试用 httptest 假 HTTP。

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// 官方市场默认地址（2026-12 核实：docs「Heat & Stats」给出的统计服务是
// echomusic-plugin-marketplace.hoowhoami.dpdns.org；任务里的旧域名已 404）。
const (
	DefaultMarketCatalogURL = "https://raw.githubusercontent.com/hoowhoami/EchoMusicNextPlugins/main/echo-plugins.json"
	DefaultMarketStatsURL   = "https://echomusic-plugin-marketplace.hoowhoami.dpdns.org/v1/plugins/stats"
	DefaultMarketRawBase    = "https://raw.githubusercontent.com"
	DefaultMarketTarBase    = "https://codeload.github.com"
	DefaultMarketSourceID   = "github:hoowhoami/echomusicnextplugins"
	DefaultMarketRepo       = "https://github.com/hoowhoami/EchoMusicNextPlugins"
	DefaultMarketRef        = "main"
)

// ErrMarketIncompatible 表示市场条目不是本应用可加载的声明式插件。
var ErrMarketIncompatible = errors.New("plugin: 该市场插件与当前声明式插件宿主不兼容")

// MarketEntry 是市场列表里的一条插件。
type MarketEntry struct {
	ID          string
	Name        string
	Version     string
	Author      string
	Description string
	Homepage    string
	Tags        []string
	Score       int64

	Repo     string // 原始仓库 URL
	Ref      string
	Path     string // 插件目录相对仓库根
	SourceID string

	Installable        bool
	IncompatibleReason string
}

// Market 是插件市场客户端。零值不可用，使用 DefaultMarket 或自建。
type Market struct {
	Client      *http.Client
	CatalogURL  string
	StatsURL    string
	RawBase     string
	TarBase     string
	SourceID    string
	DefaultRepo string
	DefaultRef  string
}

// DefaultMarket 返回官方市场配置。网络请求只在调用 Catalog/Install 时发生。
func DefaultMarket() *Market {
	return &Market{
		Client:      &http.Client{Timeout: 15 * time.Second},
		CatalogURL:  DefaultMarketCatalogURL,
		StatsURL:    DefaultMarketStatsURL,
		RawBase:     DefaultMarketRawBase,
		TarBase:     DefaultMarketTarBase,
		SourceID:    DefaultMarketSourceID,
		DefaultRepo: DefaultMarketRepo,
		DefaultRef:  DefaultMarketRef,
	}
}

type marketCatalog struct {
	Plugins []marketCatalogItem `json:"plugins"`
}

type marketCatalogItem struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Author      string   `json:"author"`
	Homepage    string   `json:"homepage"`
	Path        string   `json:"path"`
	Repo        string   `json:"repo"`
	Ref         string   `json:"ref"`
	Tags        []string `json:"tags"`
}

// Catalog 拉取索引，并发补齐每个条目的清单信息与热度。索引请求失败返回
// 错误；单个插件详情失败只标记该条不可安装，不影响整页浏览。
func (m *Market) Catalog(ctx context.Context) ([]MarketEntry, error) {
	if m == nil || m.Client == nil || strings.TrimSpace(m.CatalogURL) == "" {
		return nil, errors.New("plugin: 未配置插件市场")
	}
	raw, err := m.get(ctx, m.CatalogURL, 2<<20)
	if err != nil {
		return nil, err
	}
	var cat marketCatalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("plugin: 解析市场索引失败: %w", err)
	}
	entries := make([]MarketEntry, 0, len(cat.Plugins))
	for _, item := range cat.Plugins {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		repo := strings.TrimSpace(item.Repo)
		if repo == "" {
			repo = m.DefaultRepo
		}
		ref := strings.TrimSpace(item.Ref)
		if ref == "" {
			ref = m.DefaultRef
		}
		entries = append(entries, MarketEntry{
			ID: id, Name: firstNonEmpty(item.Name, id), Author: item.Author,
			Description: item.Description, Homepage: item.Homepage,
			Tags: append([]string(nil), item.Tags...),
			Repo: repo, Ref: ref, Path: strings.Trim(strings.TrimSpace(item.Path), "/"),
			SourceID: m.SourceID,
		})
	}
	// 并发补齐详情：8 路并发、单条失败只影响本条。真实官方索引约 20 条，
	// 首次打开市场约 1-2 秒；无网络时索引本身就会失败并显示诚实话术。
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := range entries {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m.detail(ctx, &entries[i])
		}(i)
	}
	wg.Wait()
	m.applyStats(ctx, entries)
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Score != entries[j].Score {
			return entries[i].Score > entries[j].Score
		}
		return entries[i].ID < entries[j].ID
	})
	return entries, nil
}

// Find 按 id 返回带详情的一条市场条目。
func (m *Market) Find(ctx context.Context, id string) (MarketEntry, error) {
	entries, err := m.Catalog(ctx)
	if err != nil {
		return MarketEntry{}, err
	}
	for _, e := range entries {
		if e.ID == id {
			return e, nil
		}
	}
	return MarketEntry{}, ErrNotFound
}

func (m *Market) detail(ctx context.Context, e *MarketEntry) {
	owner, repo, ok := splitRepo(e.Repo)
	if !ok {
		e.IncompatibleReason = "市场条目的仓库地址无效"
		return
	}
	base := strings.TrimRight(m.RawBase, "/") + "/" + owner + "/" + repo + "/" + url.PathEscape(e.Ref)
	dir := base
	if e.Path != "" {
		dir += "/" + e.Path
	}
	// 1) 本应用 plugin.json（严格 schema 1）。
	if raw, err := m.get(ctx, dir+"/plugin.json", 1<<20); err == nil {
		var manifest Manifest
		if err := decodeManifest(raw, &manifest); err == nil {
			if err := manifest.Validate(); err == nil {
				e.Installable = true
				e.Name = firstNonEmpty(manifest.Name, e.Name)
				e.Version = manifest.Version
				e.Author = firstNonEmpty(manifest.Author, e.Author)
				e.Description = firstNonEmpty(manifest.Description, e.Description)
				e.Homepage = firstNonEmpty(manifest.Homepage, e.Homepage)
				return
			}
		}
		e.IncompatibleReason = "plugin.json 不是本应用支持的声明式清单"
	}
	// 2) EchoMusicNext 的 manifest.json：只取展示信息，不给安装能力。
	if raw, err := m.get(ctx, dir+"/manifest.json", 1<<20); err == nil {
		var meta struct {
			Format      string `json:"format"`
			Name        string `json:"name"`
			Version     string `json:"version"`
			Author      string `json:"author"`
			Description string `json:"description"`
			Homepage    string `json:"homepage"`
		}
		if json.Unmarshal(raw, &meta) == nil {
			e.Name = firstNonEmpty(meta.Name, e.Name)
			e.Version = meta.Version
			e.Author = firstNonEmpty(meta.Author, e.Author)
			e.Description = firstNonEmpty(meta.Description, e.Description)
			e.Homepage = firstNonEmpty(meta.Homepage, e.Homepage)
			if meta.Format == "echomod" {
				e.IncompatibleReason = "EchoMusicNext QML/JS 插件（.echomod），当前声明式插件宿主不支持"
			} else {
				e.IncompatibleReason = "没有本应用可加载的 plugin.json"
			}
			return
		}
	}
	if e.IncompatibleReason == "" {
		e.IncompatibleReason = "无法读取插件清单（plugin.json/manifest.json）"
	}
}

func (m *Market) applyStats(ctx context.Context, entries []MarketEntry) {
	if m.StatsURL == "" || len(entries) == 0 {
		return
	}
	type queryItem struct {
		SourceID string `json:"sourceId"`
		PluginID string `json:"pluginId"`
	}
	query := struct {
		Plugins []queryItem `json:"plugins"`
	}{Plugins: make([]queryItem, 0, len(entries))}
	for _, e := range entries {
		query.Plugins = append(query.Plugins, queryItem{SourceID: e.SourceID, PluginID: e.ID})
	}
	body, err := json.Marshal(query)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.StatsURL, strings.NewReader(string(body)))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.Client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return
	}
	var out struct {
		OK      bool `json:"ok"`
		Plugins []struct {
			PluginID string `json:"pluginId"`
			Stats    struct {
				Score int64 `json:"score"`
			} `json:"stats"`
		} `json:"plugins"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || !out.OK {
		return
	}
	scores := make(map[string]int64, len(out.Plugins))
	for _, p := range out.Plugins {
		scores[p.PluginID] = p.Stats.Score
	}
	for i := range entries {
		entries[i].Score = scores[entries[i].ID]
	}
}

// Install 下载市场条目对应仓库子目录，并走 Manager 现有的安装事务。已安装
// 同 id 时走 UpdateDir（同样校验暂存副本后原子替换）。
func (m *Market) Install(ctx context.Context, id string, mgr *Manager) (Entry, error) {
	entry, err := m.Find(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	if !entry.Installable {
		if entry.IncompatibleReason != "" {
			return Entry{}, fmt.Errorf("%w：%s", ErrMarketIncompatible, entry.IncompatibleReason)
		}
		return Entry{}, ErrMarketIncompatible
	}
	owner, repo, ok := splitRepo(entry.Repo)
	if !ok {
		return Entry{}, errors.New("plugin: 市场仓库地址无效")
	}
	data, err := m.downloadTar(ctx, owner, repo, entry.Ref)
	if err != nil {
		return Entry{}, err
	}
	tmp, err := os.MkdirTemp("", "echomusic-plugin-market-*")
	if err != nil {
		return Entry{}, fmt.Errorf("plugin: 创建市场插件临时目录失败: %w", err)
	}
	defer os.RemoveAll(tmp)
	if err := extractRepoSubdir(data, repo, entry.Ref, entry.Path, tmp); err != nil {
		return Entry{}, err
	}
	if _, exists := mgr.Get(entry.ID); exists {
		return mgr.UpdateDir(tmp)
	}
	return mgr.InstallDir(tmp)
}

func (m *Market) downloadTar(ctx context.Context, owner, repo, ref string) ([]byte, error) {
	base := strings.TrimRight(m.TarBase, "/")
	if base == "" {
		base = DefaultMarketTarBase
	}
	u := base + "/" + owner + "/" + repo + "/tar.gz/" + url.PathEscape(ref)
	return m.get(ctx, u, 40<<20)
}

func (m *Market) get(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := m.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("plugin: 市场请求 HTTP 状态 %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("plugin: 市场响应超过大小上限")
	}
	return data, nil
}

func splitRepo(raw string) (owner, repo string, ok bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSuffix(raw, "/")
	raw = strings.TrimSuffix(raw, ".git")
	if raw == "" {
		return "", "", false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://github.com/" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Host, "github.com") {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// extractRepoSubdir 从 GitHub codeload tar.gz 中只解出 repoPath 子目录。
// 拒绝绝对路径/..、符号链接与超限内容；最终目录可直接交给 InstallDir。
func extractRepoSubdir(data []byte, repo, ref, repoPath, dst string) error {
	prefix := repo + "-" + strings.ReplaceAll(ref, "/", "-") + "/"
	if repoPath != "" {
		prefix += strings.Trim(repoPath, "/") + "/"
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("plugin: 市场包不是有效 gzip: %w", err)
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	var total int64
	files := 0
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("plugin: 读取市场包失败: %w", err)
		}
		name := path.Clean(strings.TrimPrefix(hdr.Name, "./"))
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		rel := strings.TrimPrefix(name, prefix)
		if rel == "" || rel == "." {
			continue
		}
		if strings.HasPrefix(rel, "../") || strings.Contains(rel, "/../") || path.IsAbs(rel) {
			return errors.New("plugin: 市场包包含越界路径")
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if !isSubdir(dst, target) {
			return errors.New("plugin: 市场包路径越界")
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			files++
			if files > maxPluginFiles {
				return errors.New("plugin: 市场包文件数超过上限")
			}
			if hdr.Size < 0 || hdr.Size > maxPluginFileBytes {
				return errors.New("plugin: 市场包单文件超过上限")
			}
			total += hdr.Size
			if total > maxPluginBytes {
				return errors.New("plugin: 市场包总大小超过上限")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(f, io.LimitReader(tr, hdr.Size))
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink, tar.TypeLink:
			return errors.New("plugin: 市场包不允许符号链接")
		}
	}
	if files == 0 {
		return errors.New("plugin: 市场包里没有插件文件")
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
