package services

// 云盘上传编排（user_cloud_upload 五阶段）。
//
// 传输：auth/initiate/part/complete 走 apiutil 的 BSS 直传
// （RequestCloudUpload），add 走 mcloud 加密信封。服务层负责把本地文件切成
// 1 MiB 分片、计算整文件 MD5、按阶段推进并给出进度；写操作不自动重试。
// 文件路径与错误细节不写日志/ApiError（错误只保留固定文案）。

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"probe/api/user_cloud_match"
	"probe/api/user_cloud_upload"
	"probe/apierr"
	"probe/apiutil"
	"probe/store"
)

const (
	// CloudUploadPartBytes 对齐 user_cloud_upload.rs:16：1 MiB 分片。
	CloudUploadPartBytes = 1024 * 1024
	// cloudUploadMaxBytes 对齐 CloudUploadService.cpp:368：单文件 100 MB 上限。
	cloudUploadMaxBytes = 100 * 1024 * 1024
	// CloudUploadStageMatch 是上传前的指纹匹配阶段（不属于 user_cloud_upload
	// 五阶段；对齐 CloudUploadService.cpp:672-681 的 Hash lookup）。
	CloudUploadStageMatch = "match"
)

// cloudUploadExtensions 对齐 CloudUploadService.cpp:23-24 的允许扩展名。
var cloudUploadExtensions = map[string]struct{}{
	"aac": {}, "aif": {}, "aiff": {}, "amr": {}, "ape": {}, "caf": {}, "dff": {},
	"dsf": {}, "flac": {}, "m4a": {}, "mp3": {}, "oga": {}, "ogg": {}, "opus": {},
	"wav": {}, "wave": {}, "wma": {},
}

// CloudUploadService 是云盘上传的编排入口。
type CloudUploadService struct {
	st     *store.Store
	client uploadModeClient
}

// uploadModeClient 是模式化传输（apiutil.Client 天然满足）。
type uploadModeClient interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// CloudUploadRequest 是一次单文件上传的入参。Path 必填；Name/Ext 留空时从
// 文件名推导。AuthorName/DurationMS/AudioID/AlbumAudioID/HashStd 用于 add 阶段
// 的曲目信息（未知时留空/0，由云端自动匹配；不伪造匹配结果）。
type CloudUploadRequest struct {
	Path         string
	Name         string
	Ext          string
	AuthorName   string
	DurationMS   uint64
	AudioID      uint64
	AlbumAudioID uint64
	HashStd      string
}

// CloudUploadProgress 是上传过程中的阶段进度。
type CloudUploadProgress struct {
	Stage    string
	Part     uint32
	Parts    uint32
	Sent     uint64
	Total    uint64
	Instant  bool
	FileName string
}

// CloudUploadResult 是一次上传的结果。
type CloudUploadResult struct {
	Instant    bool
	StoredHash string
}

// NewCloudUpload 构造服务。
func NewCloudUpload(st *store.Store, client uploadModeClient) *CloudUploadService {
	return &CloudUploadService{st: st, client: client}
}

// CloudUploadSupported 报告当前版本是否具备 BSS 直传能力。真实 *apiutil.Client
// 实现了 user_cloud_upload.UploadTransport，因此运行时为 true；测试替身未实现
// 该能力时如实返回 false。
func (s *CloudUploadService) CloudUploadSupported() bool {
	if s == nil || s.client == nil {
		return false
	}
	_, ok := s.client.(user_cloud_upload.UploadTransport)
	return ok
}

func (s *CloudUploadService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

func (s *CloudUploadService) transport() (user_cloud_upload.UploadTransport, *apierr.ApiError) {
	ut, ok := s.client.(user_cloud_upload.UploadTransport)
	if !ok || ut == nil {
		return nil, apierr.New(apierr.KindUnsupported, "云盘上传需要外部 BSS 传输，当前版本不支持")
	}
	return ut, nil
}

func (s *CloudUploadService) execute(ctx context.Context, id apiutil.Identity, ut user_cloud_upload.UploadTransport, q user_cloud_upload.Query) (*user_cloud_upload.BssData, error) {
	dto, apiErr := user_cloud_upload.Execute(ctx, s.client, ut, id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	data, ok := dto.(*user_cloud_upload.BssData)
	if !ok {
		return nil, apierr.New(apierr.KindInternal, "云盘上传返回类型不符")
	}
	return data, nil
}

func (s *CloudUploadService) run(ctx context.Context, q user_cloud_upload.Query) (*user_cloud_upload.BssData, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	ut, apiErr := s.transport()
	if apiErr != nil {
		return nil, apiErr
	}
	return s.execute(ctx, id, ut, q)
}

// Auth 申请上传授权。
func (s *CloudUploadService) Auth(ctx context.Context, hash string) (*user_cloud_upload.BssData, error) {
	return s.run(ctx, user_cloud_upload.Query{Stage: user_cloud_upload.StageAuth, Hash: hash})
}

// Initiate 初始化分片上传。
func (s *CloudUploadService) Initiate(ctx context.Context, hash, ext, authorization string) (*user_cloud_upload.BssData, error) {
	return s.run(ctx, user_cloud_upload.Query{Stage: user_cloud_upload.StageInitiate, Hash: hash, Ext: ext, Authorization: authorization})
}

// Part 上传一个分片（data 为 base64）。
func (s *CloudUploadService) Part(ctx context.Context, hash string, transfer user_cloud_upload.Transfer, data string, part uint32) (*user_cloud_upload.BssData, error) {
	return s.run(ctx, user_cloud_upload.Query{Stage: user_cloud_upload.StagePart, Hash: hash, Transfer: transfer, Data: data, Part: part})
}

// Complete 合并分片。
func (s *CloudUploadService) Complete(ctx context.Context, hash string, transfer user_cloud_upload.Transfer, parts uint32) (*user_cloud_upload.BssData, error) {
	return s.run(ctx, user_cloud_upload.Query{Stage: user_cloud_upload.StageComplete, Hash: hash, Transfer: transfer, Parts: parts})
}

// Add 把已上传的文件登记进云盘（mcloud 加密信封，独立于 BSS 传输）。
func (s *CloudUploadService) Add(ctx context.Context, file user_cloud_upload.CloudFile) (*user_cloud_upload.AddData, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	add, apiErr := user_cloud_upload.ExecuteAdd(ctx, s.client, id, file)
	if apiErr != nil {
		return nil, apiErr
	}
	return add, nil
}

// Match 按文件指纹查询云盘已有歌曲（user_cloud_match）。返回结果供上传前
// 补全 add 阶段的 hash_std / audio_id / album_audio_id；未匹配返回空列表。
func (s *CloudUploadService) Match(ctx context.Context, hash string) (*user_cloud_match.Matches, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return s.match(ctx, id, hash)
}

func (s *CloudUploadService) match(ctx context.Context, id apiutil.Identity, hash string) (*user_cloud_match.Matches, error) {
	matches, apiErr := user_cloud_match.Execute(ctx, s.client, id, user_cloud_match.Query{Hash: hash})
	if apiErr != nil {
		return nil, apiErr
	}
	return matches, nil
}

// cloudUploadMetadata 是从匹配结果合并出的 add 阶段曲目信息。
type cloudUploadMetadata struct {
	AuthorName   string
	StandardHash string
	AudioID      uint64
	AlbumAudioID uint64
}

// mergeCloudUploadMatch 对齐 CloudUploadService.cpp:589-608 的 applyLookup(Hash)：
// 首条可用匹配（audio_info.hash、audio_id、album_audio_id 至少有一个）生效；
// 已有值不覆盖；无匹配时 hash_std 回退到文件 MD5（C++ f.standardHash = f.hash）。
func mergeCloudUploadMatch(req CloudUploadRequest, fileHash string, matches []user_cloud_match.Match) cloudUploadMetadata {
	meta := cloudUploadMetadata{
		AuthorName:   req.AuthorName,
		StandardHash: strings.ToLower(strings.TrimSpace(req.HashStd)),
		AudioID:      req.AudioID,
		AlbumAudioID: req.AlbumAudioID,
	}
	explicitHash := meta.StandardHash != ""
	if meta.StandardHash == "" {
		meta.StandardHash = fileHash
	}
	for _, m := range matches {
		hash := ""
		if m.AudioInfo != nil {
			hash = strings.ToLower(strings.TrimSpace(m.AudioInfo.Hash))
		}
		var audioID, albumAudioID uint64
		if m.AudioID != nil {
			audioID = *m.AudioID
		}
		if m.AlbumAudioID != nil {
			albumAudioID = *m.AlbumAudioID
		}
		if hash == "" && audioID == 0 && albumAudioID == 0 {
			continue
		}
		if hash != "" && !explicitHash {
			meta.StandardHash = hash
		}
		if meta.AuthorName == "" {
			meta.AuthorName = m.AuthorName
		}
		if meta.AudioID == 0 && audioID > 0 {
			meta.AudioID = audioID
		}
		if meta.AlbumAudioID == 0 && albumAudioID > 0 {
			meta.AlbumAudioID = albumAudioID
		}
		break
	}
	return meta
}

// Upload 执行完整的五阶段上传。progress 可为 nil；回调在调用 goroutine 内执行。
func (s *CloudUploadService) Upload(ctx context.Context, req CloudUploadRequest, progress func(CloudUploadProgress)) (*CloudUploadResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	ut, apiErr := s.transport()
	if apiErr != nil {
		return nil, apiErr
	}
	file, apiErr := inspectCloudUploadFile(ctx, req)
	if apiErr != nil {
		return nil, apiErr
	}
	notify := func(p CloudUploadProgress) {
		if progress != nil {
			p.FileName = file.name
			progress(p)
		}
	}

	// 上传前按文件 MD5 匹配云盘已有歌曲：不跳过上传，只把匹配到的标准 hash /
	// audio_id / album_audio_id 补进 add（云端已有同 hash 文件时仍走秒传）。
	notify(CloudUploadProgress{Stage: CloudUploadStageMatch, Total: file.size})
	matches, err := s.match(ctx, id, file.hash)
	if err != nil {
		return nil, err
	}
	meta := mergeCloudUploadMatch(req, file.hash, matches.Matches)

	notify(CloudUploadProgress{Stage: user_cloud_upload.StageAuth, Total: file.size})
	auth, err := s.execute(ctx, id, ut, user_cloud_upload.Query{Stage: user_cloud_upload.StageAuth, Hash: file.hash})
	if err != nil {
		return nil, err
	}
	if auth.Authorization == "" {
		return nil, apierr.New(apierr.KindBusiness, "上传授权为空")
	}

	notify(CloudUploadProgress{Stage: user_cloud_upload.StageInitiate, Total: file.size})
	init, err := s.execute(ctx, id, ut, user_cloud_upload.Query{
		Stage: user_cloud_upload.StageInitiate, Hash: file.hash, Ext: file.ext, Authorization: auth.Authorization,
	})
	if err != nil {
		return nil, err
	}

	result := &CloudUploadResult{}
	storedHash := ""
	if init.UploadID == "" {
		// 秒传：服务端已有同 hash 文件，直接进入 add。
		if init.Hash == "" {
			return nil, apierr.New(apierr.KindBusiness, "上传服务未返回有效会话")
		}
		result.Instant = true
		storedHash = init.Filename
		if storedHash == "" {
			storedHash = init.Hash
		}
		notify(CloudUploadProgress{Stage: user_cloud_upload.StageAdd, Total: file.size, Instant: true})
	} else {
		transfer := user_cloud_upload.Transfer{
			Host: init.ExternalHost, Authorization: auth.Authorization, UploadID: init.UploadID,
		}
		parts := uint32((file.size + CloudUploadPartBytes - 1) / CloudUploadPartBytes)
		input, openErr := os.Open(file.path)
		if openErr != nil {
			return nil, apierr.New(apierr.KindInput, "读取音频文件失败")
		}
		defer input.Close()
		var sent uint64
		for part := uint32(1); part <= parts; part++ {
			remaining := file.size - sent
			chunkSize := uint64(CloudUploadPartBytes)
			if remaining < chunkSize {
				chunkSize = remaining
			}
			chunk := make([]byte, chunkSize)
			if _, readErr := io.ReadFull(input, chunk); readErr != nil {
				return nil, apierr.New(apierr.KindInput, "读取音频文件失败")
			}
			notify(CloudUploadProgress{Stage: user_cloud_upload.StagePart, Part: part, Parts: parts, Sent: sent, Total: file.size})
			if _, err := s.execute(ctx, id, ut, user_cloud_upload.Query{
				Stage: user_cloud_upload.StagePart, Hash: file.hash, Transfer: transfer,
				Data: base64.StdEncoding.EncodeToString(chunk), Part: part,
			}); err != nil {
				return nil, err
			}
			sent += chunkSize
			notify(CloudUploadProgress{Stage: user_cloud_upload.StagePart, Part: part, Parts: parts, Sent: sent, Total: file.size})
		}
		notify(CloudUploadProgress{Stage: user_cloud_upload.StageComplete, Part: parts, Parts: parts, Sent: file.size, Total: file.size})
		complete, err := s.execute(ctx, id, ut, user_cloud_upload.Query{
			Stage: user_cloud_upload.StageComplete, Hash: file.hash, Transfer: transfer, Parts: parts,
		})
		if err != nil {
			return nil, err
		}
		storedHash = complete.Filename
		if storedHash == "" {
			storedHash = file.hash
		}
		notify(CloudUploadProgress{Stage: user_cloud_upload.StageAdd, Sent: file.size, Total: file.size})
	}

	result.StoredHash = storedHash
	_, err = s.Add(ctx, user_cloud_upload.CloudFile{
		Name: file.name, Ext: file.ext, AuthorName: meta.AuthorName,
		Hash: storedHash, HashStd: meta.StandardHash,
		AudioID: meta.AudioID, AlbumAudioID: meta.AlbumAudioID,
		Size: file.size, Timelen: req.DurationMS,
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

type cloudUploadFile struct {
	path    string
	name    string
	ext     string
	hash    string
	size    uint64
	modTime time.Time
}

func inspectCloudUploadFile(ctx context.Context, req CloudUploadRequest) (*cloudUploadFile, *apierr.ApiError) {
	if err := ctx.Err(); err != nil {
		return nil, apierr.New(apierr.KindCancelled, "操作已取消")
	}
	path := strings.TrimSpace(req.Path)
	if path == "" {
		return nil, apierr.New(apierr.KindInput, "请选择要上传的音频文件")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, apierr.New(apierr.KindInput, "无法读取音频文件")
	}
	size := uint64(info.Size())
	if size == 0 || size > cloudUploadMaxBytes {
		return nil, apierr.New(apierr.KindInput, "文件为空或超过 100 MB")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = filepath.Base(path)
	}
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(req.Ext), "."))
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	}
	if _, ok := cloudUploadExtensions[ext]; !ok {
		return nil, apierr.New(apierr.KindInput, "不支持的音频格式")
	}
	hash, apiErr := md5File(ctx, path, size)
	if apiErr != nil {
		return nil, apiErr
	}
	after, err := os.Stat(path)
	if err != nil || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return nil, apierr.New(apierr.KindInput, "文件读取失败或读取期间发生变化")
	}
	return &cloudUploadFile{path: path, name: name, ext: ext, hash: hash, size: size, modTime: info.ModTime()}, nil
}

func md5File(ctx context.Context, path string, size uint64) (string, *apierr.ApiError) {
	input, err := os.Open(path)
	if err != nil {
		return "", apierr.New(apierr.KindInput, "读取音频文件失败")
	}
	defer input.Close()
	return md5Reader(ctx, input, size)
}

// md5Reader 分块计算 MD5，并在每块前后响应 ctx 取消。独立成函数便于用
// 阻塞 reader 精确测试大文件中途取消，而不依赖真实磁盘速度。
func md5Reader(ctx context.Context, input io.Reader, size uint64) (string, *apierr.ApiError) {
	digest := md5.New()
	buf := make([]byte, 1<<20)
	var total uint64
	for total < size {
		if err := ctx.Err(); err != nil {
			return "", apierr.New(apierr.KindCancelled, "操作已取消")
		}
		n, readErr := input.Read(buf)
		if n > 0 {
			_, _ = digest.Write(buf[:n])
			total += uint64(n)
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return "", apierr.New(apierr.KindCancelled, "操作已取消")
			}
			return "", apierr.New(apierr.KindInput, "读取音频文件失败")
		}
	}
	if err := ctx.Err(); err != nil {
		return "", apierr.New(apierr.KindCancelled, "操作已取消")
	}
	if total != size {
		return "", apierr.New(apierr.KindInput, "读取音频文件失败")
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
