package services

// 收藏（红心）服务：likedRow 选择默认收藏歌单 + 复用 playlist_tracks_add/del。

import (
	"context"
	"strings"
	"testing"

	"probe/api/user_playlist"
	"probe/domain"
)

const likedPlaylistsJSON = `{"status":1,"error_code":0,"data":{"info":[
	{"listid":2,"name":"我喜欢的音乐","pic":"","count":"2","type":0,"is_edit":1,"is_def":1},
	{"listid":11,"name":"收藏","pic":"","count":0,"type":1}
],"userid":900001,"total_ver":1,"list_count":2,"collect_count":0,"album_count":0}}`

const favoriteTracksJSON = `{"status":1,"error_code":0,"data":{"info":[
	{"mixsongid":"111","hash":"a1b2c3d4e5f60718293a4b5c6d7e8f90","name":"歌手 - 第一首.mp3","timelen":1000,
	 "album_id":"222","albuminfo":{"id":222,"name":"专辑"},"singerinfo":[{"id":1,"name":"歌手"}],"fileid":9001,"sort":0}
],"count":"1","page":1,"pagesize":300,"userid":900001,"listid":2,"list_ver":979}}`

func TestLikedRowRule(t *testing.T) {
	liked := func(id uint64, title string, def *uint32) user_playlist.UserPlaylist {
		return user_playlist.UserPlaylist{CloudListID: &id, Title: title, DefaultKind: def}
	}
	one := uint32(1)
	cases := []struct {
		name  string
		items []user_playlist.UserPlaylist
		want  int
	}{
		{"我喜欢的音乐", []user_playlist.UserPlaylist{liked(1, "别的", nil), liked(2, "我喜欢的音乐", nil)}, 1},
		{"含喜欢", []user_playlist.UserPlaylist{liked(1, "我的收藏", nil), liked(2, "喜欢这首歌", nil)}, 1},
		{"is_def", []user_playlist.UserPlaylist{liked(1, "随机", nil), liked(2, "默认", &one)}, 1},
		{"默认收藏", []user_playlist.UserPlaylist{liked(1, "x", nil), liked(2, "默认收藏", nil)}, 1},
		{"无", []user_playlist.UserPlaylist{liked(1, "x", nil)}, -1},
	}
	for _, tc := range cases {
		if got := likedRow(tc.items); got != tc.want {
			t.Errorf("%s: likedRow=%d want %d", tc.name, got, tc.want)
		}
	}
}

func TestFavoriteToggleAdds(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeWriteClient{responses: [][]byte{
		[]byte(likedPlaylistsJSON), // Playlists
		[]byte(favoriteTracksJSON), // Tracks
		[]byte(addTracksJSON),      // AddTracks
	}}
	lsvc := NewLibrary(st, lib, c)
	pw := NewPlaylistWrite(st, c)
	fav := NewFavoriteService(lsvc, pw)

	song := domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "999", Hash: "ffffffffffffffffffffffffffffffff", Title: "新歌", AlbumID: "222",
	}}
	liked, err := fav.Toggle(context.Background(), song)
	if err != nil {
		t.Fatalf("Toggle: %v", err)
	}
	if !liked {
		t.Fatal("不在收藏里应返回 liked=true")
	}
	if len(c.endpoints) != 3 {
		t.Fatalf("调用次数 %d，期望 3", len(c.endpoints))
	}
	if !strings.Contains(string(c.endpoints[2].Body), song.Hash) {
		t.Fatalf("加歌请求体应含 hash：%s", string(c.endpoints[2].Body))
	}
}

func TestFavoriteToggleRemoves(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeWriteClient{responses: [][]byte{
		[]byte(likedPlaylistsJSON),
		[]byte(favoriteTracksJSON),
		[]byte(removeTracksJSON),
	}}
	lsvc := NewLibrary(st, lib, c)
	pw := NewPlaylistWrite(st, c)
	fav := NewFavoriteService(lsvc, pw)

	// 已在收藏里（hash 与快照一致）。
	song := domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "111", Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f90", Title: "第一首",
	}}
	liked, err := fav.Toggle(context.Background(), song)
	if err != nil {
		t.Fatalf("Toggle: %v", err)
	}
	if liked {
		t.Fatal("已在收藏里应返回 liked=false")
	}
	if len(c.endpoints) != 3 {
		t.Fatalf("调用次数 %d，期望 3", len(c.endpoints))
	}
	if !strings.Contains(string(c.endpoints[2].Body), "9001") {
		t.Fatalf("移出请求体应含 file_id 9001：%s", string(c.endpoints[2].Body))
	}
}

func TestFavoriteNoLikedList(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeWriteClient{responses: [][]byte{[]byte(playlistsJSON)}} // 无「喜欢」
	lsvc := NewLibrary(st, lib, c)
	pw := NewPlaylistWrite(st, c)
	fav := NewFavoriteService(lsvc, pw)
	_, err := fav.Toggle(context.Background(), domain.SearchSong{SongSummary: domain.SongSummary{Hash: "ffffffffffffffffffffffffffffffff"}})
	if err == nil {
		t.Fatal("没有默认收藏歌单应报错")
	}
}

func TestFavoriteSetLikedAddsOnlyMissing(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeWriteClient{responses: [][]byte{
		[]byte(likedPlaylistsJSON), // Playlists
		[]byte(favoriteTracksJSON), // Tracks
		[]byte(addTracksJSON),      // AddTracks
	}}
	fav := NewFavoriteService(NewLibrary(st, lib, c), NewPlaylistWrite(st, c))

	present := domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "111", Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f90", Title: "第一首",
	}}
	fresh := domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "999", Hash: "ffffffffffffffffffffffffffffffff", Title: "新歌", AlbumID: "222",
	}}
	changed, err := fav.SetLiked(context.Background(), []domain.SearchSong{present, fresh, fresh}, true)
	if err != nil {
		t.Fatalf("SetLiked: %v", err)
	}
	if changed != 1 {
		t.Fatalf("只应新增 1 首（已在收藏的跳过、重复只提交一次），实际 %d", changed)
	}
	if len(c.endpoints) != 3 {
		t.Fatalf("调用次数 %d，期望 3（歌单 + 快照 + 一次加歌）", len(c.endpoints))
	}
	body := string(c.endpoints[2].Body)
	if !strings.Contains(body, fresh.Hash) {
		t.Fatalf("加歌请求体应含新歌 hash：%s", body)
	}
	if strings.Contains(body, present.Hash) {
		t.Fatalf("已在收藏的歌曲不应重复加入：%s", body)
	}
}

func TestFavoriteSetLikedRemovesPresent(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeWriteClient{responses: [][]byte{
		[]byte(likedPlaylistsJSON),
		[]byte(favoriteTracksJSON),
		[]byte(removeTracksJSON),
	}}
	fav := NewFavoriteService(NewLibrary(st, lib, c), NewPlaylistWrite(st, c))

	present := domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "111", Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f90", Title: "第一首",
	}}
	fresh := domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "999", Hash: "ffffffffffffffffffffffffffffffff", Title: "新歌",
	}}
	changed, err := fav.SetLiked(context.Background(), []domain.SearchSong{present, fresh}, false)
	if err != nil {
		t.Fatalf("SetLiked: %v", err)
	}
	if changed != 1 {
		t.Fatalf("只应移出快照里存在的 1 首，实际 %d", changed)
	}
	if !strings.Contains(string(c.endpoints[2].Body), "9001") {
		t.Fatalf("移出请求体应含 file_id 9001：%s", string(c.endpoints[2].Body))
	}
}

func TestFavoriteSetLikedNoChangeSkipsWrite(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeWriteClient{responses: [][]byte{
		[]byte(likedPlaylistsJSON),
		[]byte(favoriteTracksJSON),
	}}
	fav := NewFavoriteService(NewLibrary(st, lib, c), NewPlaylistWrite(st, c))

	present := domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "111", Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f90",
	}}
	changed, err := fav.SetLiked(context.Background(), []domain.SearchSong{present}, true)
	if err != nil {
		t.Fatalf("SetLiked: %v", err)
	}
	if changed != 0 {
		t.Fatalf("已在收藏里应无变更，实际 %d", changed)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("无变更不应发写请求，实际调用 %d", len(c.endpoints))
	}
}
