package services

// 歌手详情编排：详情元数据 + 分页歌曲 + 分页专辑。
//
// 端点契约见 api/artist_detail / api/artist_songs / api/artist_albums；本层
// 与 AlbumService 同一套纪律：归一化分页、映射成 domain 类型、用 store 身份
// 合成请求快照，错误文本不含 URL/token。
//
// 排序沿用上游缺省值（artist_audios_new.rs:195 → "new"，artist_albums.rs:60
// → "hot"）：本层不传 Sort，交给 api 层填空串，避免在这里另立一套默认值。

import (
	"context"
	"fmt"

	"probe/api/artist_albums"
	"probe/api/artist_author"
	"probe/api/artist_detail"
	"probe/api/artist_info"
	"probe/api/artist_memory"
	"probe/api/artist_memory_listened"
	"probe/api/artist_song_hotword"
	"probe/api/artist_song_hotword_songs"
	"probe/api/artist_songs"
	"probe/apierr"
	"probe/domain"
	"probe/store"
)

// 歌手分页参数，对齐上游缺省值与端点校验区间（1..=100）：
// 歌曲 artist_audios_new.rs:192 默认 100，专辑 artist_albums.rs:57 默认 30。
const (
	artistSongPageSize     = 100
	artistSongMaxPageSize  = 100
	artistAlbumPageSize    = 30
	artistAlbumMaxPageSize = 100
)

// ArtistService 是歌手详情/歌曲/专辑的编排入口。零值不可用，必须用 NewArtist。
type ArtistService struct {
	st     *store.Store
	client EndpointCaller
}

// NewArtist 构造歌手服务。st 用于合成身份，client 是端点传输。
func NewArtist(st *store.Store, client EndpointCaller) *ArtistService {
	return &ArtistService{st: st, client: client}
}

func (s *ArtistService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Detail 拉取歌手元数据。端点对空 data 返回 nil（上游 Option<ArtistDetail>），
// 本函数原样透传。
func (s *ArtistService) Detail(ctx context.Context, artistID uint64) (*artist_detail.ArtistDetail, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if artistID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌手 ID 无效")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return artist_detail.Execute(ctx, s.client, id, artist_detail.Query{ID: artistID})
}

// Songs 拉取一页歌手歌曲并映射成 domain.SearchSong。
// 分页越界归一化后照常请求，不报错。
func (s *ArtistService) Songs(ctx context.Context, artistID uint64, page, pageSize uint32) (*domain.Page[domain.SearchSong], error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if artistID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌手 ID 无效")
	}
	page, pageSize = normalizePage(page, pageSize, artistSongPageSize, artistSongMaxPageSize)
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	res, err := artist_songs.Execute(ctx, s.client, id, artist_songs.Query{
		ID: artistID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]domain.SearchSong, 0, len(res.Items))
	for _, song := range res.Items {
		items = append(items, domain.SearchSong{
			SongSummary: song.SongSummary,
			Metadata:    song.Metadata,
		})
	}
	return &domain.Page[domain.SearchSong]{
		Page:     &page,
		PageSize: &pageSize,
		Total:    res.Total,
		Items:    items,
	}, nil
}

// Albums 拉取一页歌手专辑。分页越界归一化后照常请求，不报错。
// 直接返回 api 层的 domain.Page[domain.AlbumSummary]，不复制切片：
// 该切片由 api 层新建，调用方改动不会影响其他请求。
func (s *ArtistService) Albums(ctx context.Context, artistID uint64, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if artistID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌手 ID 无效")
	}
	page, pageSize = normalizePage(page, pageSize, artistAlbumPageSize, artistAlbumMaxPageSize)
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return artist_albums.Execute(ctx, s.client, id, artist_albums.Query{
		ID: artistID, Page: page, PageSize: pageSize,
	})
}

// ---- 歌手资料增强（t6a）：资料章节 / 合作歌手 / 听歌足迹 / 热词找歌 ----

// Info 拉歌手资料章节与听众画像（artist_info）。
func (s *ArtistService) Info(ctx context.Context, artistID uint64) (*artist_info.ArtistInfo, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return artist_info.Execute(ctx, s.client, id, artist_info.Query{ArtistID: artistID})
}

// Author 拉歌手创作者资料与合作歌手（artist_author）。
func (s *ArtistService) Author(ctx context.Context, artistID uint64) (*artist_author.Profiles, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return artist_author.Execute(ctx, s.client, id, artist_author.Query{ArtistID: artistID})
}

// Memory 拉歌手听歌足迹（artist_memory）。
func (s *ArtistService) Memory(ctx context.Context, artistID uint64) (*artist_memory.Memory, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return artist_memory.Execute(ctx, s.client, id, artist_memory.Query{ArtistID: artistID})
}

// MemoryListened 拉歌手「听过的歌」分页（artist_memory_listened）。
func (s *ArtistService) MemoryListened(ctx context.Context, artistID uint64, page, pageSize uint32) (*artist_memory_listened.Listened, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	page, pageSize = normalizePage(page, pageSize, albumSongPageSize, albumSongMaxPageSize)
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return artist_memory_listened.Execute(ctx, s.client, id, artist_memory_listened.Query{ArtistID: artistID, Page: page, PageSize: pageSize})
}

// Hotwords 拉歌手热词（artist_song_hotword）。
func (s *ArtistService) Hotwords(ctx context.Context, artistID uint64) (*artist_song_hotword.HotWords, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return artist_song_hotword.Execute(ctx, s.client, id, artist_song_hotword.Query{ArtistID: artistID})
}

// HotwordSongs 按热词找歌（artist_song_hotword_songs）。
func (s *ArtistService) HotwordSongs(ctx context.Context, artistID uint64, word string, page, pageSize uint32) (*artist_song_hotword_songs.HotSongs, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	page, pageSize = normalizePage(page, pageSize, albumSongPageSize, albumSongMaxPageSize)
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return artist_song_hotword_songs.Execute(ctx, s.client, id, artist_song_hotword_songs.Query{ArtistID: artistID, Word: word, Page: page, PageSize: pageSize})
}
