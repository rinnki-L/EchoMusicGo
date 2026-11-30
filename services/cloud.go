package services

// 云盘读侧编排：列表 + 取址（+ 可选删除）。
//
// 依赖方向：services → api/user_cloud* / apierr / apiutil / domain / player / store，
// 不 import ui。
//
// 与播放编排（playback.go）的关键区别：云盘文件的取址走 user_cloud_url 的
// **普通 Android 签名 GET**（Gateway + CloudKey），**不是** playback 的三段链
// （song_url_auth → tracker → ...）。因此本服务自己实现 Resolve，绝不把云盘
// hash 塞进 playback.Resolve。
//
// 分页归一化复用 album.go 的 normalizePage：UI 的越界输入按默认值/上限收敛，
// 不把一次空表单当成错误弹出来。
//
// 测试缝说明：列表 / 删除走 mcloud 加密信封（AES-CBC + RSA portrait），
// api 层每次请求用随机 seed 生成信封，服务层无法构造可解密的响应（与
// playlist_write.go 同一处境）。因此这三个加密端点做成可注入的执行函数字段，
// 生产默认直连 api.Execute，单测可替换以验证入参映射与错误透传；取址走明文
// 签名 GET，单测可直接用假 client 走真实 Execute。

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"probe/api/user_cloud"
	"probe/api/user_cloud_del"
	"probe/api/user_cloud_url"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/player"
	"probe/store"
)

// 云盘列表分页参数：默认 30，上游 user_cloud.rs:55 / 端点校验区间 1..=100。
const (
	cloudPageSize    = 30
	cloudMaxPageSize = 100
)

// CloudClient 是云盘读侧需要的最小传输能力：
//   - user_cloud / user_cloud_del 走模式化请求（mcloud 信封）→ RequestEndpointMode；
//   - user_cloud_url 走普通签名 GET → RequestEndpoint。
//
// *apiutil.Client 同时满足两者。
type CloudClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// CloudQuota 是云盘配额（从 CloudCounters 映射，界面只读展示容量）。
type CloudQuota struct {
	UsedBytes      uint64
	TotalBytes     uint64
	AvailableBytes uint64
	FileCount      uint64
}

// CloudFile 是一条云盘文件的编排视图：歌曲摘要 + 取址/删除需要的身份字段。
// FileID 是删除身份（kv_id），AlbumAudioID 是取址用的 album-audio 身份，二者
// 不可互换（user_cloud.rs:267-289）。
type CloudFile struct {
	Song         domain.SongSummary
	SourceName   string
	FileID       uint64
	AlbumAudioID uint64
	AudioID      uint64
	Hash         string
	Extension    string
	SizeBytes    *uint64
	BitRateBPS   *uint64
}

// CloudPage 是一页云盘文件 + 配额计数。
type CloudPage struct {
	Files    []CloudFile
	Page     uint32
	PageSize uint32
	Total    *uint64
	Quota    CloudQuota
}

// CloudTrack 是取址所需的云盘文件身份字段（从 CloudFile 映射，供 UI 播放路径
// 反向传回 Resolve，不携带歌曲摘要等展示数据）。
type CloudTrack struct {
	Hash         string
	AlbumAudioID uint64
	AudioID      uint64
	Name         string
}

// CloudService 是云盘读侧的编排入口。零值不可用，必须用 NewCloud。
type CloudService struct {
	st     *store.Store
	client CloudClient

	// 加密端点的执行缝，见文件头说明；生产恒指向 api.Execute。
	listExec func(context.Context, user_cloud.Client, apiutil.Identity, user_cloud.Query) (*user_cloud.CloudFilesPage, error)
	urlExec  func(context.Context, user_cloud_url.Client, apiutil.Identity, user_cloud_url.Query) (*user_cloud_url.CloudSource, error)
	delExec  func(context.Context, user_cloud_del.Client, apiutil.Identity, user_cloud_del.Query) (*user_cloud_del.CloudDeleteResult, error)
}

// NewCloud 构造云盘服务。st 用于合成身份，client 是端点传输。
func NewCloud(st *store.Store, client CloudClient) *CloudService {
	return &CloudService{
		st:       st,
		client:   client,
		listExec: user_cloud.Execute,
		urlExec:  user_cloud_url.Execute,
		delExec:  user_cloud_del.Execute,
	}
}

func (s *CloudService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// List 拉取一页云盘文件。分页越界（page=0、pageSize=0 或超过上限）归一化后
// 照常请求，不报错。返回列表 + 配额计数。
func (s *CloudService) List(ctx context.Context, page, pageSize uint32) (*CloudPage, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	page, pageSize = normalizePage(page, pageSize, cloudPageSize, cloudMaxPageSize)
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	res, err := s.listExec(ctx, s.client, id, user_cloud.Query{Page: page, PageSize: pageSize})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return &CloudPage{Page: page, PageSize: pageSize, Files: []CloudFile{}}, nil
	}
	files := make([]CloudFile, 0, len(res.Page.Items))
	for _, track := range res.Page.Items {
		files = append(files, cloudFileFromTrack(track))
	}
	return &CloudPage{
		Files:    files,
		Page:     page,
		PageSize: pageSize,
		Total:    res.Page.Total,
		Quota:    cloudQuotaFrom(res.Counters),
	}, nil
}

// Resolve 取云盘文件的播放地址，映射成 player.Source。走 user_cloud_url 的
// 普通签名 GET（不经 playback 三段链）。主 URL 为空时可只走 backup；两者都空
// 才算失败（与 player.Open 的语义对齐）。
func (s *CloudService) Resolve(ctx context.Context, track CloudTrack) (player.Source, error) {
	if err := s.ready(); err != nil {
		return player.Source{}, err
	}
	if strings.TrimSpace(track.Hash) == "" {
		return player.Source{}, apierr.New(apierr.KindInput, "云盘歌曲hash无效")
	}
	id, err := Identity(s.st)
	if err != nil {
		return player.Source{}, err
	}
	src, err := s.urlExec(ctx, s.client, id, user_cloud_url.Query{
		Hash:         track.Hash,
		AlbumAudioID: track.AlbumAudioID,
		AudioID:      track.AudioID,
		Name:         track.Name,
	})
	if err != nil {
		return player.Source{}, err
	}
	if src == nil {
		return player.Source{}, fmt.Errorf("云盘音源为空")
	}
	if len(src.URLs) == 0 && len(src.BackupURLs) == 0 {
		return player.Source{}, fmt.Errorf("云盘音源没有可用 URL")
	}
	out := player.Source{Backup: append([]string(nil), src.BackupURLs...)}
	if len(src.URLs) > 0 {
		out.URL = src.URLs[0]
	}
	return out, nil
}

// Delete 删除一条云盘文件。只做入参校验与端点透传；二次确认由界面负责
// （删除不可恢复）。
func (s *CloudService) Delete(ctx context.Context, fileID, albumAudioID uint64) error {
	if err := s.ready(); err != nil {
		return err
	}
	if fileID == 0 {
		return apierr.New(apierr.KindInput, "云盘文件 ID 无效")
	}
	id, err := Identity(s.st)
	if err != nil {
		return err
	}
	target := user_cloud_del.FileTarget{KVid: fileID}
	if albumAudioID != 0 {
		v := albumAudioID
		target.AlbumAudioID = &v
	}
	_, err = s.delExec(ctx, s.client, id, user_cloud_del.Query{
		Files: []user_cloud_del.FileTarget{target},
	})
	return err
}

// cloudFileFromTrack 把 api 的 CloudFileTrack 映射成编排视图。
// AlbumAudioID 是取址用的身份：上游 identity = album_audio_id.or(kmr_album_audio_id)，
// 已写进 Song.ID（user_cloud.rs:216 / convert.go:124-132），这里解析回来。
// Hash 优先取 Song.Hash（row.hash）；缺失时退回 hash_std，避免取址时被判空。
func cloudFileFromTrack(track user_cloud.CloudFileTrack) CloudFile {
	albumAudioID, _ := strconv.ParseUint(strings.TrimSpace(track.Song.ID), 10, 64)
	hash := track.Song.Hash
	if strings.TrimSpace(hash) == "" {
		hash = track.HashStd
	}
	file := CloudFile{
		Song:         track.Song,
		SourceName:   track.SourceFileName,
		AlbumAudioID: albumAudioID,
		Hash:         hash,
		Extension:    track.Extension,
		SizeBytes:    track.SizeBytes,
		BitRateBPS:   track.BitRateBPS,
	}
	if track.FileID != nil {
		file.FileID = *track.FileID
	}
	if track.AudioID != nil {
		file.AudioID = *track.AudioID
	}
	return file
}

// cloudQuotaFrom 把 CloudCounters 映射成界面可读的配额（缺失字段按 0）。
func cloudQuotaFrom(c user_cloud.CloudCounters) CloudQuota {
	var q CloudQuota
	if c.UsedBytes != nil {
		q.UsedBytes = *c.UsedBytes
	}
	if c.MaxBytes != nil {
		q.TotalBytes = *c.MaxBytes
	}
	if c.AvailableBytes != nil {
		q.AvailableBytes = *c.AvailableBytes
	}
	if c.ListCount != nil {
		q.FileCount = *c.ListCount
	}
	return q
}
