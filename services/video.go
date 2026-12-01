package services

// MV/视频编排：详情、版权、取址、收藏列表、收藏/取消收藏。
//
// 取址（video_url）返回的是 MP4 直链（ext=mp4），与 MyGo ui/video 的 H.264+AAC/MP4 播放匹配；
// 优先选 H.264 编码、最高分辨率的 source 去取址（H.265/MKV 依赖系统解码器，未必可播）。
// URL 含签名，绝不写入日志/错误。

import (
	"context"
	"fmt"

	"probe/api/user_video_collect"
	"probe/api/video_detail"
	"probe/api/video_privilege"
	"probe/api/video_url"
	"probe/api/videocollect"
	"probe/apierr"
	"probe/apiutil"
	"probe/store"
)

// VideoClient 需要三种传输：明文 / 云 / clear_defaults。
type VideoClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// VideoService 是 MV/视频的编排入口。
type VideoService struct {
	st     *store.Store
	client VideoClient
}

// NewVideo 构造视频服务。
func NewVideo(st *store.Store, client VideoClient) *VideoService {
	return &VideoService{st: st, client: client}
}

func (s *VideoService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Detail 取 MV 详情（video_detail）。
func (s *VideoService) Detail(ctx context.Context, id string) ([]video_detail.Video, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return video_detail.Execute(ctx, s.client, identity, video_detail.Query{ID: id})
}

// Privilege 取视频版权/展示元数据（video_privilege）。
func (s *VideoService) Privilege(ctx context.Context, hash string) ([]video_privilege.Row, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return video_privilege.Execute(ctx, s.client, identity, video_privilege.Query{Hash: hash})
}

// URL 按视频 hash 取直链（video_url）。
func (s *VideoService) URL(ctx context.Context, hash string) (*video_url.VideoUrl, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return video_url.Execute(ctx, s.client, identity, video_url.Query{Hash: hash})
}

// Collected 取收藏的 MV 列表（user_video_collect）。
func (s *VideoService) Collected(ctx context.Context, page, pageSize uint32) (*user_video_collect.VideoPage, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return user_video_collect.Execute(ctx, s.client, identity, user_video_collect.Query{Page: page, PageSize: pageSize})
}

// Collect 收藏 MV。
func (s *VideoService) Collect(ctx context.Context, videoID uint64) (*videocollect.Ack, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return videocollect.Execute(ctx, s.client, identity, videoID, false)
}

// Uncollect 取消收藏 MV。
func (s *VideoService) Uncollect(ctx context.Context, videoID uint64) (*videocollect.Ack, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return videocollect.Execute(ctx, s.client, identity, videoID, true)
}

// quality 定义播放优先级（fhd > hd > qhd > sd > ld）。
var videoQualityRank = map[string]int{"fhd": 5, "hd": 4, "qhd": 3, "sd": 2, "ld": 1}

// PlayableHash 从视频详情里选一个适合 ui/video 播放的 source hash：
// 优先 H.264 编码（MP4/AAC），按 fhd..ld；没有 H.264 时退回任意编码里分辨率最高的。
func PlayableHash(v video_detail.Video) string {
	bestHash, bestRank := "", -1
	var fallbackHash string
	var fallbackRank = -1
	for _, src := range v.Sources {
		if src.Hash == "" {
			continue
		}
		rank := videoQualityRank[src.Quality]
		if src.Codec == "H.264" && rank > bestRank {
			bestHash, bestRank = src.Hash, rank
		}
		if rank > fallbackRank {
			fallbackHash, fallbackRank = src.Hash, rank
		}
	}
	if bestHash != "" {
		return bestHash
	}
	return fallbackHash
}

// PlayURLForVideo 选可播 source 的 hash 并取址。
func (s *VideoService) PlayURLForVideo(ctx context.Context, v video_detail.Video) (*video_url.VideoUrl, error) {
	hash := PlayableHash(v)
	if hash == "" {
		return nil, apierr.New(apierr.KindInput, "该视频没有可用的播放地址")
	}
	return s.URL(ctx, hash)
}
