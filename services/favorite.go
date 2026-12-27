package services

// 收藏（红心）编排：对齐上游 Qt 侧 likedRow 语义——把「红心」写成账号默认
// 收藏歌单的一首歌，而不是自造一个协议端点。
//
// 依据 EchoMusicNext services/library/UserPlaylistModel.cpp:134-152 likedRow()：
// 默认收藏歌单按标题与身份分四轮挑选：
//   pass0 标题 ==「我喜欢的音乐」
//   pass1 标题含「喜欢」
//   pass2 default_kind（is_def）== 1
//   pass3 标题 ==「默认收藏」
// 行必须带账号 cloud list id 才合格。
//
// 加入/移出复用现有 playlist_tracks_add / playlist_tracks_del（见
// PlaybackLibraryActions.cpp:300-344 toggleFavoriteTrack）：加入用歌名/hash/
// album id/song id；移出用新鲜读取拿到的 file_id。绝不改 api 层，也不新增
// 470c938 之外的端点。

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"probe/api/user_playlist"
	"probe/domain"
)

// 收藏服务错误。
var (
	ErrFavoriteUnavailable = errors.New("services: 缺少收藏所需依赖")
	ErrFavoriteNoHash      = errors.New("services: 曲目缺少 hash，无法收藏")
	ErrFavoriteNoLikedList = errors.New("services: 找不到默认收藏歌单")
	ErrFavoriteNoFileID    = errors.New("services: 曲目缺少歌单文件标识，无法取消收藏")
)

// FavoriteService 把红心落到默认收藏歌单。
type FavoriteService struct {
	lib *LibraryService
	pw  *PlaylistWriteService
}

// NewFavoriteService 组装收藏服务。
func NewFavoriteService(lib *LibraryService, pw *PlaylistWriteService) *FavoriteService {
	return &FavoriteService{lib: lib, pw: pw}
}

// LikedTracks 返回默认收藏歌单（我喜爱的音乐）的曲目（只读）。
//
// 云歌单端点对「收藏」类歌单可能返回 count=0（LESSON §三），此时回退到公开
// 端点（CreatorGlobalID → GlobalID）；两条路径都失败才上抛。找不到合格歌单
// 时返回 ErrFavoriteNoLikedList。
func (s *FavoriteService) LikedTracks(ctx context.Context) ([]domain.SongSummary, error) {
	if s == nil || s.lib == nil {
		return nil, ErrFavoriteUnavailable
	}
	items, err := s.lib.Playlists(ctx)
	if err != nil {
		return nil, err
	}
	i := likedRow(items)
	if i < 0 {
		return nil, ErrFavoriteNoLikedList
	}
	it := items[i]
	songs, err := s.lib.PlaylistTracks(ctx, *it.CloudListID)
	if err == nil && len(songs) > 0 {
		return songs, nil
	}
	gid := strings.TrimSpace(it.CreatorGlobalID)
	if gid == "" {
		gid = strings.TrimSpace(it.GlobalID)
	}
	if gid != "" {
		if entries, err2 := s.lib.CollectedPlaylistTracks(ctx, gid); err2 == nil {
			out := make([]domain.SongSummary, 0, len(entries))
			for _, e := range entries {
				out = append(out, e.Song)
			}
			return out, nil
		}
	}
	return songs, err
}

// LikedCloudList 返回默认收藏歌单的 cloud list id；没有合格歌单时 ok=false。
func (s *FavoriteService) LikedCloudList(ctx context.Context) (uint64, bool, error) {
	if s == nil || s.lib == nil {
		return 0, false, ErrFavoriteUnavailable
	}
	items, err := s.lib.Playlists(ctx)
	if err != nil {
		return 0, false, err
	}
	if i := likedRow(items); i >= 0 {
		return *items[i].CloudListID, true, nil
	}
	return 0, false, nil
}

// likedRow 按上游四轮规则挑默认收藏歌单，返回下标或 -1。
func likedRow(items []user_playlist.UserPlaylist) int {
	for pass := 0; pass < 4; pass++ {
		for i := range items {
			it := &items[i]
			if it.CloudListID == nil {
				continue
			}
			title := strings.TrimSpace(it.Title)
			ok := false
			switch pass {
			case 0:
				ok = title == "我喜欢的音乐"
			case 1:
				ok = strings.Contains(title, "喜欢")
			case 2:
				ok = it.DefaultKind != nil && *it.DefaultKind == 1
			case 3:
				ok = title == "默认收藏"
			}
			if ok {
				return i
			}
		}
	}
	return -1
}

// FavoriteState 报告当前曲目是否已在默认收藏歌单里。歌单不存在时装态为
// 未知（liked=false, known=false）。
func (s *FavoriteService) FavoriteState(ctx context.Context, song domain.SearchSong) (liked bool, known bool, err error) {
	if s == nil || s.lib == nil || s.pw == nil {
		return false, false, ErrFavoriteUnavailable
	}
	listID, ok, err := s.LikedCloudList(ctx)
	if err != nil || !ok {
		return false, false, err
	}
	snap, err := s.pw.Tracks(ctx, listID)
	if err != nil {
		return false, false, err
	}
	return snapshotHas(snap, song), true, nil
}

// Toggle 切换收藏：已在则移出并返回 liked=false，不在则加入并返回 liked=true。
func (s *FavoriteService) Toggle(ctx context.Context, song domain.SearchSong) (liked bool, err error) {
	if s == nil || s.lib == nil || s.pw == nil {
		return false, ErrFavoriteUnavailable
	}
	if strings.TrimSpace(song.Hash) == "" {
		return false, ErrFavoriteNoHash
	}
	listID, ok, err := s.LikedCloudList(ctx)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, ErrFavoriteNoLikedList
	}
	snap, err := s.pw.Tracks(ctx, listID)
	if err != nil {
		return false, err
	}
	if entry, present := snapshotEntry(snap, song); present {
		if entry.FileID == 0 {
			return true, ErrFavoriteNoFileID
		}
		if _, err := s.pw.RemoveTracks(ctx, listID, []uint64{entry.FileID}); err != nil {
			return true, err
		}
		return false, nil
	}
	albumID, _ := strconv.ParseUint(strings.TrimSpace(song.AlbumID), 10, 64)
	var songID uint64
	if v, ok := songIDOf(song); ok {
		songID = v
	}
	if _, err := s.pw.AddTracks(ctx, listID, []AddTrack{{
		Title: song.Title, Hash: song.Hash, AlbumID: albumID, SongID: songID,
	}}); err != nil {
		return false, err
	}
	return true, nil
}

func snapshotHas(snap *PlaylistTrackSnapshot, song domain.SearchSong) bool {
	_, ok := snapshotEntry(snap, song)
	return ok
}

// SetLiked 把一批歌曲设为收藏（liked=true）或取消收藏：默认收藏歌单与曲目
// 快照各只读一次，再按差集批量加入/移出，返回实际变更的曲目数。
// 已处于目标状态的歌曲会被跳过；重复的 song 只提交一次。
func (s *FavoriteService) SetLiked(ctx context.Context, songs []domain.SearchSong, liked bool) (int, error) {
	if s == nil || s.lib == nil || s.pw == nil {
		return 0, ErrFavoriteUnavailable
	}
	if len(songs) == 0 {
		return 0, nil
	}
	listID, ok, err := s.LikedCloudList(ctx)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrFavoriteNoLikedList
	}
	snap, err := s.pw.Tracks(ctx, listID)
	if err != nil {
		return 0, err
	}

	if liked {
		adds := make([]AddTrack, 0, len(songs))
		seen := make(map[string]struct{}, len(songs))
		for _, song := range songs {
			if strings.TrimSpace(song.Hash) == "" {
				return 0, ErrFavoriteNoHash
			}
			if snapshotHas(snap, song) {
				continue
			}
			key := favoriteSongKey(song)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			albumID, _ := strconv.ParseUint(strings.TrimSpace(song.AlbumID), 10, 64)
			var songID uint64
			if v, ok := songIDOf(song); ok {
				songID = v
			}
			adds = append(adds, AddTrack{
				Title: song.Title, Hash: song.Hash, AlbumID: albumID, SongID: songID,
			})
		}
		changed := 0
		for start := 0; start < len(adds); start += trackWriteChunk {
			end := min(start+trackWriteChunk, len(adds))
			if _, err := s.pw.AddTracks(ctx, listID, adds[start:end]); err != nil {
				return changed, err
			}
			changed += end - start
		}
		return changed, nil
	}

	removes := make([]uint64, 0, len(songs))
	seenFiles := make(map[uint64]struct{}, len(songs))
	for _, song := range songs {
		entry, present := snapshotEntry(snap, song)
		if !present {
			continue
		}
		if entry.FileID == 0 {
			return 0, ErrFavoriteNoFileID
		}
		if _, dup := seenFiles[entry.FileID]; dup {
			continue
		}
		seenFiles[entry.FileID] = struct{}{}
		removes = append(removes, entry.FileID)
	}
	changed := 0
	for start := 0; start < len(removes); start += trackWriteChunk {
		end := min(start+trackWriteChunk, len(removes))
		if _, err := s.pw.RemoveTracks(ctx, listID, removes[start:end]); err != nil {
			return changed, err
		}
		changed += end - start
	}
	return changed, nil
}

// favoriteSongKey 给去重用的歌曲身份：优先 hash，退回歌曲 ID。
func favoriteSongKey(song domain.SearchSong) string {
	if strings.TrimSpace(song.Hash) != "" {
		return "h:" + strings.ToLower(strings.TrimSpace(song.Hash))
	}
	return "i:" + song.ID
}

func snapshotEntry(snap *PlaylistTrackSnapshot, song domain.SearchSong) (PlaylistTrackEntry, bool) {
	if snap == nil {
		return PlaylistTrackEntry{}, false
	}
	for _, e := range snap.Tracks {
		if song.Hash != "" && strings.EqualFold(e.Song.Hash, song.Hash) {
			return e, true
		}
		if song.ID != "" && e.Song.ID == song.ID {
			return e, true
		}
	}
	return PlaylistTrackEntry{}, false
}

// songIDOf 取收藏 add 需要的 song id：优先 AudioID（Audioid），否则 SongSummary.ID。
func songIDOf(song domain.SearchSong) (uint64, bool) {
	if song.AudioID != nil && *song.AudioID != 0 {
		return *song.AudioID, true
	}
	if id, err := strconv.ParseUint(strings.TrimSpace(song.ID), 10, 64); err == nil {
		return id, true
	}
	return 0, false
}
