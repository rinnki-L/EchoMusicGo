package services

// 概念免费听编排：场景配置（ai_free_scene）+ 场景推荐流（ai_free_scene_recommend）。

import (
	"context"
	"fmt"

	"probe/api/ai_free_scene"
	"probe/api/ai_free_scene_recommend"
	"probe/api/ai_recommend_song"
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
		summary := s.Song.SongSummary
		summary.HasAccompaniment = s.Song.Metadata.HasAccompaniment
		out = append(out, domain.SearchSong{SongSummary: summary})
	}
	return out, nil
}

// FreeListenSongPage 是免费听页的一页结果（ai_recommend_song 无限滚动）。
type FreeListenSongPage struct {
	Songs     []domain.SearchSong
	CardTitle string
	CardID    uint64
	HasMore   bool // 本页歌曲数达到页大小时认为还有下一页；上游无显式 is_end。
}

// FreeListenSongPage 拉一页免费听推荐流（/concepts/v1/ai/recommend_song）。
// page 从 1 起，pageSize 缺省 30；source 传 2（登录态个性化）。
func (s *FreeListenService) FreeListenSongPage(ctx context.Context, page, pageSize uint32) (*FreeListenSongPage, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = 30
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	res, err := ai_recommend_song.Execute(ctx, s.client, id, ai_recommend_song.Query{
		Page: page, PageSize: pageSize, Source: 2,
	})
	if err != nil {
		return nil, err
	}
	out := &FreeListenSongPage{Songs: make([]domain.SearchSong, 0), HasMore: false}
	if res == nil {
		return out, nil
	}
	for _, song := range res.Songs {
		summary := song.SongSummary
		summary.HasAccompaniment = song.Metadata.HasAccompaniment
		out.Songs = append(out.Songs, domain.SearchSong{SongSummary: summary})
	}
	if res.CardInfo != nil {
		out.CardTitle = res.CardInfo.CardTitle
		if res.CardInfo.CardID != nil {
			out.CardID = *res.CardInfo.CardID
		}
	}
	out.HasMore = len(out.Songs) >= int(pageSize)
	return out, nil
}
