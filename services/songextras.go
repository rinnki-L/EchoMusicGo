package services

// 歌曲长尾数据编排：批量音质权限（privilege_lite）、歌手图片（images_audio）、
// 高潮段（song_climax）、上榜详情（song_ranking_filter，song_ranking 的 details 分支）。
//
// 四个端点都匿名可用（设备身份即可）。images_audio 走 clear_defaults 传输，
// 其余走普通网关/CDN。依赖方向：services → api/… + apiutil + store，不碰 ui。

import (
	"context"
	"fmt"

	"probe/api/images_audio"
	"probe/api/privilege_lite"
	"probe/api/song_climax"
	"probe/api/song_ranking_filter"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// SongExtrasClient 是歌曲长尾端点所需传输能力：普通请求 + clear_defaults
// （images_audio）。*apiutil.Client 天然满足；测试注入假实现。
type SongExtrasClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// SongExtrasService 是歌曲长尾数据的编排入口。零值不可用，必须用 NewSongExtras。
type SongExtrasService struct {
	st     *store.Store
	client SongExtrasClient
}

// NewSongExtras 构造歌曲长尾数据服务。st 用于合成身份，client 是端点传输。
func NewSongExtras(st *store.Store, client SongExtrasClient) *SongExtrasService {
	return &SongExtrasService{st: st, client: client}
}

func (s *SongExtrasService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Privileges 批量查询歌曲各档音质权限（privilege_lite）。
func (s *SongExtrasService) Privileges(ctx context.Context, resources []privilege_lite.ResourceQuery) ([]domain.ResourcePrivileges, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return privilege_lite.Execute(ctx, s.client, id, privilege_lite.Query{Resources: resources})
}

// ArtistImages 按资源分组查询歌手图片（images_audio）。count<=0 时服务层按
// 图片端点默认值 5 处理；api/images_audio 本身仍对显式 0 按上游 1..=50 校验拒绝。
func (s *SongExtrasService) ArtistImages(ctx context.Context, resources []images_audio.Resource, count uint32) ([][]images_audio.ArtistImages, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if count == 0 {
		count = 5
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return images_audio.Execute(ctx, s.client, id, images_audio.Query{Resources: resources, Count: count})
}

// Climax 查询歌曲高潮段起止毫秒（song_climax）。
func (s *SongExtrasService) Climax(ctx context.Context, hash string) ([]song_climax.ClimaxSegment, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return song_climax.Execute(ctx, s.client, id, song_climax.Query{Hash: hash})
}

// RankingFilter 查询歌曲上榜详情（song_ranking_filter），是 song_ranking 的 details 分支。
func (s *SongExtrasService) RankingFilter(ctx context.Context, albumAudioID uint64, page, pageSize uint32) (*song_ranking_filter.Ranking, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return song_ranking_filter.Execute(ctx, s.client, id, song_ranking_filter.Query{
		AlbumAudioID: albumAudioID, Page: page, PageSize: pageSize,
	})
}
