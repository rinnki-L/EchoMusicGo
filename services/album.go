package services

// 专辑详情编排：详情元数据 + 分页曲目。
//
// 端点契约见 api/album_detail 与 api/album_songs；本层只做三件事：
//  1. 归一化分页参数（0 → 默认值，超上限 → 上限），不把 UI 的越界输入当错误；
//  2. 把 AlbumTrack 映射成 domain.SearchSong，供播放队列直接使用；
//  3. 用 store 里的设备/账号身份合成一次请求快照。
//
// 分页结果复用 domain.Page（与 api 层同一形态），UI 直接读 Items/Total。
// 错误纪律（AGENTS.md 硬约束）：只透传 api 层错误或返回固定文案，
// 绝不把 URL、签名 query、token 拼进 error。

import (
	"context"
	"fmt"

	"probe/api/album_audios"
	"probe/api/album_detail"
	"probe/api/album_dycover"
	"probe/api/album_songs"
	"probe/api/longaudio_album_detail"
	"probe/apierr"
	"probe/domain"
	"probe/store"
)

// 专辑曲目分页参数，对齐上游 album_songs.rs:172-186 与 :347：
// 默认 PageSize=30，端点只接受 1..=100。
const (
	albumSongPageSize    = 30
	albumSongMaxPageSize = 100
)

// AlbumService 是专辑详情/曲目的编排入口。零值不可用，必须用 NewAlbum。
type AlbumService struct {
	st      *store.Store
	client  EndpointCaller
	artwork ArtworkCaller
}

// ArtworkCaller 是固定公开 artwork 传输（动态专辑封面）的最小接口；
// apiutil.Client 天然满足，假客户端不满足时 DynamicCover 返回固定文案错误。
type ArtworkCaller interface {
	AlbumArtwork(ctx context.Context, params map[string]string) ([]byte, error)
}

// NewAlbum 构造专辑服务。st 用于合成身份，client 是端点传输。
func NewAlbum(st *store.Store, client EndpointCaller) *AlbumService {
	s := &AlbumService{st: st, client: client}
	if ac, ok := client.(ArtworkCaller); ok {
		s.artwork = ac
	}
	return s
}

func (s *AlbumService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Detail 拉取专辑元数据。端点对空 data 返回 nil（上游 Option<AlbumDetail>），
// 本函数原样透传，不伪造空对象。
func (s *AlbumService) Detail(ctx context.Context, albumID uint64) (*album_detail.AlbumDetail, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if albumID == 0 {
		return nil, apierr.New(apierr.KindInput, "专辑 ID 无效")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return album_detail.Execute(ctx, s.client, id, album_detail.Query{ID: albumID})
}

// Songs 拉取一页专辑曲目并映射成 domain.SearchSong。
// 分页越界（page=0、pageSize=0 或超过上限）归一化后照常请求，不报错。
// AlbumTracks.DiscCount 不放进 Page（它不是分页字段），当前调用方不需要。
func (s *AlbumService) Songs(ctx context.Context, albumID uint64, page, pageSize uint32) (*domain.Page[domain.SearchSong], error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if albumID == 0 {
		return nil, apierr.New(apierr.KindInput, "专辑 ID 无效")
	}
	page, pageSize = normalizePage(page, pageSize, albumSongPageSize, albumSongMaxPageSize)
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	tracks, err := album_songs.Execute(ctx, s.client, id, album_songs.Query{
		ID: albumID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]domain.SearchSong, 0, len(tracks.Page.Items))
	for _, track := range tracks.Page.Items {
		summary := track.Song
		summary.HasAccompaniment = track.HasAccompaniment
		items = append(items, domain.SearchSong{
			SongSummary: summary,
			Metadata:    track.Metadata,
		})
	}
	return &domain.Page[domain.SearchSong]{
		Page:     &page,
		PageSize: &pageSize,
		Total:    tracks.Page.Total,
		Items:    items,
	}, nil
}

// Audios 拉取专辑联合详情（album_audios）：增强元数据（时长/标签/曲风/评分/动态
// 封面）+ 一页曲目 + 碟数。分页越界归一化后照常请求。供 UI 做专辑详情增强。
func (s *AlbumService) Audios(ctx context.Context, albumID uint64, page, pageSize uint32) (*album_audios.AlbumAudios, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if albumID == 0 {
		return nil, apierr.New(apierr.KindInput, "专辑 ID 无效")
	}
	page, pageSize = normalizePage(page, pageSize, albumSongPageSize, albumSongMaxPageSize)
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return album_audios.Execute(ctx, s.client, id, album_audios.Query{ID: albumID, Page: page, PageSize: pageSize})
}

// Categories 批量解析专辑内容分类（longaudio_album_detail），用于有声书识别。
func (s *AlbumService) Categories(ctx context.Context, albumIDs []uint64) (map[string]uint32, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return longaudio_album_detail.Execute(ctx, s.client, id, longaudio_album_detail.Query{IDs: albumIDs})
}

// DynamicCover 拉当前曲目的动态专辑封面视频 URL 列表（无视频返回 nil, nil）。
// audio 是 album_audio_id（MixSongID），album 是专辑 id；两者都 0 时由端点拒绝。
func (s *AlbumService) DynamicCover(ctx context.Context, audio, album uint64) ([]string, error) {
	if s == nil || s.st == nil {
		return nil, fmt.Errorf("services: 缺少存储")
	}
	if s.artwork == nil {
		return nil, fmt.Errorf("services: 缺少 artwork 传输")
	}
	cover, err := album_dycover.Execute(ctx, s.artwork, album_dycover.Query{AlbumAudioID: audio, AlbumID: album})
	if err != nil {
		return nil, err
	}
	if cover == nil {
		return nil, nil
	}
	return cover.URLs, nil
}

// normalizePage 归一化分页参数：页码至少 1，PageSize 取默认值并夹到上限。
// 与 api 层的 apivalidate.Page 分工：api 只做最后一道防线并报错，服务层面向
// UI 的越界输入选择归一化，避免一次空表单就弹错误。artist.go 复用本函数。
func normalizePage(page, pageSize, defaultSize, maxSize uint32) (uint32, uint32) {
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = defaultSize
	}
	if pageSize > maxSize {
		pageSize = maxSize
	}
	return page, pageSize
}
