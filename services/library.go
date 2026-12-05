package services

// 资料库编排：云端歌单列表 / 歌单曲目 / 收藏数 / 评论数，并把结果缓存到
// SQLite 主资料库，供离线读取。
//
// 缓存纪律（LESSON.md §三）：`v4/get_list_all_file_v3` 对「收藏」歌单返回
// count=0，这是服务端行为，不是 Go 解码 bug。本服务不改 api 层 convert，
// 也不为收藏歌单伪造曲目；缓存里没有就返回空，由调用方按 owned/collected
// 决定展示方式。

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"probe/api/comment_count"
	"probe/api/favorite_count"
	"probe/api/playlist_track_all"
	"probe/api/playlist_track_all_new"
	"probe/api/user_playlist"
	"probe/apierr"
	"probe/domain"
	"probe/store"
)

// 云歌单分页参数。曲目端点 PageSize 上限 300（playlist_track_all_new.rs:218-251）；
// 公开歌单端点上限 200（playlist_track_all.rs:134-140）。
const (
	libraryPlaylistPageSize    = 100
	libraryPlaylistMaxPages    = 50
	libraryTrackPageSize       = 300
	libraryTrackMaxPages       = 50
	libraryPublicTrackPageSize = 200
)

// LibraryService 是歌单/曲目/计数的编排入口。零值不可用，必须用 NewLibrary。
type LibraryService struct {
	st     *store.Store
	lib    *store.Library
	client EndpointCaller
}

// NewLibrary 构造资料库服务。st 用于合成身份，lib 是 SQLite 缓存。
func NewLibrary(st *store.Store, lib *store.Library, client EndpointCaller) *LibraryService {
	return &LibraryService{st: st, lib: lib, client: client}
}

func (s *LibraryService) ready() error {
	if s == nil || s.st == nil || s.lib == nil {
		return fmt.Errorf("services: 缺少存储或资料库")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Playlists 分页拉取当前账号云歌单并 upsert 到 SQLite。
// 未登录时 api 层返回 authentication 错误，本函数原样上抛。
func (s *LibraryService) Playlists(ctx context.Context) ([]user_playlist.UserPlaylist, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}

	var items []user_playlist.UserPlaylist
	var total *uint64
	for page := uint32(1); page <= libraryPlaylistMaxPages; page++ {
		res, apiErr := user_playlist.Execute(ctx, s.client, id, user_playlist.Query{
			Page: page, PageSize: libraryPlaylistPageSize,
		})
		if apiErr != nil {
			return nil, apiErr
		}
		total = res.Page.Total
		items = append(items, res.Page.Items...)
		if len(res.Page.Items) == 0 {
			break
		}
		if total != nil && uint64(len(items)) >= *total {
			break
		}
	}

	records := make([]store.PlaylistRecord, 0, len(items))
	for _, p := range items {
		if p.CloudListID == nil {
			continue
		}
		var count *uint32
		if p.SongCount != nil {
			c := *p.SongCount
			if c > 0xffffffff {
				c = 0xffffffff
			}
			v := uint32(c)
			count = &v
		}
		records = append(records, store.PlaylistRecord{
			ID:        strconv.FormatUint(*p.CloudListID, 10),
			Title:     p.Title,
			CoverURL:  p.CoverURL,
			SongCount: count,
			Kind:      string(p.Kind),
		})
	}
	if err := s.lib.UpsertPlaylists(records); err != nil {
		return nil, err
	}
	return items, nil
}

// PlaylistTracks 分页拉取云歌单全部曲目，替换 SQLite 中的曲目索引后返回。
// 收藏歌单可能返回 0 曲目（服务端行为），此时缓存被清空而不是留下旧数据。
func (s *LibraryService) PlaylistTracks(ctx context.Context, cloudListID uint64) ([]domain.SongSummary, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}

	var collected []domain.SongSummary
	var total *uint64
	for page := uint32(1); page <= libraryTrackMaxPages; page++ {
		res, apiErr := playlist_track_all_new.Execute(ctx, s.client, id, playlist_track_all_new.Query{
			CloudListID: cloudListID, Page: page, PageSize: libraryTrackPageSize,
		})
		if apiErr != nil {
			return nil, apiErr
		}
		total = res.Page.Total
		for _, track := range res.Page.Items {
			collected = append(collected, track.Song)
		}
		if len(res.Page.Items) == 0 {
			break
		}
		if total != nil && uint64(len(collected)) >= *total {
			break
		}
	}

	songs := dedupeSongs(collected)
	if err := s.lib.ReplacePlaylistTracks(strconv.FormatUint(cloudListID, 10), songs); err != nil {
		return nil, err
	}
	return songs, nil
}

// CachedPlaylistTracks 离线读取 SQLite 中缓存的歌单曲目（按云端顺序）。
func (s *LibraryService) CachedPlaylistTracks(playlistID string) ([]domain.SongSummary, error) {
	if s == nil || s.lib == nil {
		return nil, fmt.Errorf("services: 缺少资料库")
	}
	return s.lib.PlaylistTracks(playlistID)
}

// CollectedPlaylistTracks 拉收藏歌单曲目。
//
// 云歌单端点 `v4/get_list_all_file_v3` 对 kind=collected 返回 count=0
// （LESSON.md §三，2026-11-30 实测），所以收藏歌单要走公开端点：
// `pubsongs/v2/get_other_list_file_nofilt` 认 global_collection_id。
// 入参必须是公开标识（PlaylistRow.PublicGlobalID：优先 creator_global_id），
// 直接喂自己的 global_collection_id 在部分歌单上会被服务端当成「自己的歌单」
// 而返回空。这里只读，不写 SQLite 曲目索引（收藏歌单的云端顺序与自建不同源）；
// 带回收藏时间供「按收藏时间」排序。
func (s *LibraryService) CollectedPlaylistTracks(ctx context.Context, globalID string) ([]PlaylistTrackEntry, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	globalID = strings.TrimSpace(globalID)
	if globalID == "" {
		return nil, apierr.New(apierr.KindInput, "收藏歌单缺少公开标识")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}

	var entries []PlaylistTrackEntry
	var total *uint64
	for page := uint32(1); page <= libraryTrackMaxPages; page++ {
		res, apiErr := playlist_track_all.Execute(ctx, s.client, id, playlist_track_all.Query{
			GlobalID: globalID, Page: page, PageSize: libraryPublicTrackPageSize,
		})
		if apiErr != nil {
			return nil, apiErr
		}
		if res == nil {
			break
		}
		total = res.Total
		for _, track := range res.Items {
			entry := PlaylistTrackEntry{Song: track.Song}
			if track.FileID != nil {
				entry.FileID = *track.FileID
			}
			if track.CollectedAtSeconds != nil {
				entry.CollectedAt = *track.CollectedAtSeconds
			}
			entries = append(entries, entry)
		}
		if len(res.Items) == 0 {
			break
		}
		if total != nil && uint64(len(entries)) >= *total {
			break
		}
	}
	return dedupeEntries(entries), nil
}

// FavoriteCount 查询歌曲收藏数。端点按 mixsongid（album_audio_id）批量取，
// 不接受 hash；调用方需先拿到 mix song id。
func (s *LibraryService) FavoriteCount(ctx context.Context, mixSongIDs ...uint64) ([]favorite_count.Count, error) {
	if s == nil || s.client == nil {
		return nil, fmt.Errorf("services: 缺少传输客户端")
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	return favorite_count.Execute(ctx, s.client, id, favorite_count.Query{IDs: mixSongIDs})
}

// CommentCount 查询歌曲评论数（端点按 hash）。
func (s *LibraryService) CommentCount(ctx context.Context, hash string) (*uint64, error) {
	if s == nil || s.client == nil {
		return nil, fmt.Errorf("services: 缺少传输客户端")
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	return comment_count.Execute(ctx, s.client, id, comment_count.Query{Hash: hash})
}

// dedupeSongs 保留首次出现顺序并丢弃空 ID；与 SQLite 的 (playlist_id, song_id)
// 主键口径一致，返回给调用方的列表与缓存内容一致。
func dedupeSongs(in []domain.SongSummary) []domain.SongSummary {
	out := make([]domain.SongSummary, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, s := range in {
		if s.ID == "" {
			continue
		}
		if _, ok := seen[s.ID]; ok {
			continue
		}
		seen[s.ID] = struct{}{}
		out = append(out, s)
	}
	return out
}

// dedupeEntries 与 dedupeSongs 同口径，保留首次出现的收藏时间。
func dedupeEntries(in []PlaylistTrackEntry) []PlaylistTrackEntry {
	out := make([]PlaylistTrackEntry, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, e := range in {
		if e.Song.ID == "" {
			continue
		}
		if _, ok := seen[e.Song.ID]; ok {
			continue
		}
		seen[e.Song.ID] = struct{}{}
		out = append(out, e)
	}
	return out
}
