package services

// MV 详情/取址/收藏编排：把 api 层的 video_detail / video_url /
// mv_collect(-del) 组合给 UI 的 MV 页用。
//
// 只做三件事：合成身份快照、调用端点、原样透传错误（错误纪律见 AGENTS.md）。
// video_detail 走 clear_defaults 传输、mv_collect 走云信封，因此这里要求
// 比 EndpointCaller 更宽的传输接口（apiutil.Client 天然满足）。

import (
	"context"
	"fmt"

	"probe/api/mv_collect"
	"probe/api/mv_collect_del"
	"probe/api/video_detail"
	"probe/api/video_url"
	"probe/api/videokit"
	"probe/apierr"
	"probe/apiutil"
	"probe/store"
)

// MvClient 是 MV 服务需要的传输能力：普通请求 + 云信封 + 清空默认值。
// apiutil.Client 天然满足。
type MvClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// MvService 是 MV 详情/取址/收藏的编排入口。零值不可用，必须用 NewMv。
type MvService struct {
	st     *store.Store
	client MvClient
}

// NewMv 构造 MV 服务。
func NewMv(st *store.Store, client MvClient) *MvService {
	return &MvService{st: st, client: client}
}

func (s *MvService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Detail 按视频 ID 拉详情（video_detail）。空 data 返回 nil，不伪造对象。
func (s *MvService) Detail(ctx context.Context, id string) (*videokit.Video, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if id == "" {
		return nil, apierr.New(apierr.KindInput, "视频 ID 无效")
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	videos, err := video_detail.Execute(ctx, s.client, identity, video_detail.Query{ID: id})
	if err != nil {
		return nil, err
	}
	if len(videos) == 0 {
		return nil, nil
	}
	return &videos[0], nil
}

// Stream 按视频 hash 取直链（video_url）。未命中返回 nil。
func (s *MvService) Stream(ctx context.Context, hash string) (*video_url.VideoURL, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return video_url.Execute(ctx, s.client, identity, video_url.Query{Hash: hash})
}

// Collect 收藏（collect=true → mv_collect）或取消收藏（→ mv_collect_del）。
func (s *MvService) Collect(ctx context.Context, id uint64, collect bool) error {
	if err := s.ready(); err != nil {
		return err
	}
	if id == 0 {
		return apierr.New(apierr.KindInput, "视频 ID 无效")
	}
	identity, err := Identity(s.st)
	if err != nil {
		return err
	}
	if collect {
		_, err = mv_collect.Execute(ctx, s.client, identity, mv_collect.Query{ID: id})
	} else {
		_, err = mv_collect_del.Execute(ctx, s.client, identity, mv_collect_del.Query{ID: id})
	}
	return err
}
