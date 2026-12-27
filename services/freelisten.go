package services

// 概念免费听编排：场景配置（ai_free_scene）+ 场景推荐流（ai_free_scene_recommend）。

import (
	"context"
	"fmt"

	"probe/api/ai_free_scene"
	"probe/api/ai_free_scene_recommend"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// discoveryCaller 是带 request_discovery 传输的客户端（apiutil.Client 满足）。
type discoveryCaller interface {
	EndpointCaller
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// FreeListenService 是概念免费听编排入口。
type FreeListenService struct {
	st     *store.Store
	client discoveryCaller
}

func NewFreeListen(st *store.Store, client discoveryCaller) *FreeListenService {
	return &FreeListenService{st: st, client: client}
}

func (s *FreeListenService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Scenes 拉场景配置（服务端目录，不硬编码）。
func (s *FreeListenService) Scenes(ctx context.Context) ([]ai_free_scene.Scene, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return ai_free_scene.Execute(ctx, s.client, id)
}

// SceneSongs 拉某个场景标签的推荐歌曲流，映射成 SearchSong。
func (s *FreeListenService) SceneSongs(ctx context.Context, tagID uint32) ([]domain.SearchSong, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	res, err := ai_free_scene_recommend.Execute(ctx, s.client, id, ai_free_scene_recommend.Query{TagID: tagID})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	out := make([]domain.SearchSong, 0, len(res.Songs))
	for _, s := range res.Songs {
		out = append(out, domain.SearchSong{SongSummary: s.Song.SongSummary})
	}
	return out, nil
}
