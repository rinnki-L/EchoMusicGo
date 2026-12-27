package services

// 歌曲听歌足迹编排：音乐指数、上榜记录、指数趋势、播放页「与我有关」。

import (
	"context"
	"fmt"

	"probe/api/play_page_related"
	"probe/api/song_exponent"
	"probe/api/song_exponent_rank"
	"probe/api/song_exponent_trend"
	"probe/store"
)

// SongFootprintService 是歌曲资料页「听歌足迹」编排入口。
type SongFootprintService struct {
	st     *store.Store
	client EndpointCaller
}

func NewSongFootprint(st *store.Store, client EndpointCaller) *SongFootprintService {
	return &SongFootprintService{st: st, client: client}
}

func (s *SongFootprintService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

func (s *SongFootprintService) Exponent(ctx context.Context, mixID uint64) (*song_exponent.Exponent, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return song_exponent.Execute(ctx, s.client, id, song_exponent.Query{MixSongID: mixID})
}

func (s *SongFootprintService) ExponentRank(ctx context.Context, mixID uint64) (*song_exponent_rank.RankCharts, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return song_exponent_rank.Execute(ctx, s.client, id, song_exponent_rank.Query{AlbumAudioID: mixID})
}

func (s *SongFootprintService) ExponentTrend(ctx context.Context, mixID uint64, days uint16) (*song_exponent_trend.Trend, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return song_exponent_trend.Execute(ctx, s.client, id, song_exponent_trend.Query{MixSongID: mixID, Days: days})
}

func (s *SongFootprintService) Related(ctx context.Context, songID, artistID uint64) (*play_page_related.Related, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return play_page_related.Execute(ctx, s.client, id, play_page_related.Query{SongID: songID, ArtistID: artistID})
}
