package services

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"probe/apierr"
	"probe/store"
)

const playlistsJSON = `{"status":1,"error_code":0,"data":{
	"info":[
		{"listid":2,"name":"自建","pic":"http://img/{size}/a.jpg","count":"213","type":0,"is_edit":1},
		{"listid":11,"name":"收藏","pic":"http://img/{size}/b.jpg","count":0,"type":1}
	],
	"userid":900001,"total_ver":979,"list_count":2,"collect_count":0,"album_count":0}}`

const tracksJSON = `{"status":1,"error_code":0,"data":{
	"info":[
		{"mixsongid":"111","hash":"abcdef0123456789abcdef0123456789","name":"歌手 - 第一首.mp3","timelen":1000,
		 "album_id":"222","albuminfo":{"id":222,"name":"专辑"},"singerinfo":[{"id":1,"name":"歌手"}],
		 "cover":"http://img/{size}/c.jpg"},
		{"mixsongid":"333","hash":"fedcba9876543210fedcba9876543210","name":"第二首","timelen":2000,
		 "album_id":"222","singerinfo":[]}
	],
	"count":"2","page":1,"pagesize":300,"userid":900001,"listid":2,"list_ver":979}}`

func loggedInStore(t *testing.T) *store.Store {
	t.Helper()
	st := openStore(t)
	if err := st.Write(store.CredentialsFile, store.Credentials{UserID: 900001, Token: "TOK"}, true); err != nil {
		t.Fatal(err)
	}
	return st
}

func openLibrary(t *testing.T) *store.Library {
	t.Helper()
	lib, err := store.OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	return lib
}

func TestLibraryPlaylistsCachesOnce(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: [][]byte{[]byte(playlistsJSON), []byte(playlistsJSON)}}
	s := NewLibrary(st, lib, c)

	items, err := s.Playlists(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Title != "自建" {
		t.Fatalf("歌单不符: %+v", items)
	}
	cached, err := lib.CachedPlaylists()
	if err != nil {
		t.Fatal(err)
	}
	if len(cached) != 2 {
		t.Fatalf("缓存歌单=%d, want 2", len(cached))
	}
	byID := map[string]store.PlaylistRecord{}
	for _, p := range cached {
		byID[p.ID] = p
	}
	if p := byID["2"]; p.Kind != "owned" || p.SongCount == nil || *p.SongCount != 213 {
		t.Fatalf("自建歌单缓存不符: %+v", p)
	}
	if p := byID["11"]; p.Kind != "collected" || p.SongCount == nil || *p.SongCount != 0 {
		t.Fatalf("收藏歌单缓存不符: %+v", p)
	}

	// 重复拉取不产生重复行。
	if _, err := s.Playlists(context.Background()); err != nil {
		t.Fatal(err)
	}
	cached, err = lib.CachedPlaylists()
	if err != nil {
		t.Fatal(err)
	}
	if len(cached) != 2 {
		t.Fatalf("重复拉取后缓存歌单=%d, want 2", len(cached))
	}
	if ep := c.endpoints[0]; ep.Path != "/v7/get_all_list" || ep.Router != "cloudlist.service.kugou.com" {
		t.Fatalf("歌单端点不符: %+v", ep)
	}
}

func TestLibraryPlaylistTracksCachesAndReadsOffline(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: [][]byte{[]byte(tracksJSON), []byte(tracksJSON)}}
	s := NewLibrary(st, lib, c)

	songs, err := s.PlaylistTracks(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 || songs[0].ID != "111" || songs[1].ID != "333" {
		t.Fatalf("曲目不符: %+v", songs)
	}
	if songs[0].Title != "第一首" || songs[0].Hash == "" {
		t.Fatalf("曲目字段不符: %+v", songs[0])
	}

	offline, err := s.CachedPlaylistTracks("2")
	if err != nil {
		t.Fatal(err)
	}
	if len(offline) != 2 || offline[0].ID != "111" || offline[1].ID != "333" {
		t.Fatalf("离线读取不符: %+v", offline)
	}
	if offline[0].Title != songs[0].Title || offline[0].AlbumID != songs[0].AlbumID {
		t.Fatalf("离线与在线字段不一致: %+v vs %+v", offline[0], songs[0])
	}

	// 再次拉取：替换而非追加。
	if _, err := s.PlaylistTracks(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	offline, err = s.CachedPlaylistTracks("2")
	if err != nil {
		t.Fatal(err)
	}
	if len(offline) != 2 {
		t.Fatalf("重复拉取后曲目=%d, want 2", len(offline))
	}
	if ep := c.endpoints[0]; ep.Path != "/v4/get_list_all_file_v3" || ep.Router != "cloudlist.service.kugou.com" {
		t.Fatalf("曲目端点不符: %+v", ep)
	}
}

func TestLibraryPlaylistTracksDedupesRepeatedSongs(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	dup := `{"status":1,"error_code":0,"data":{"info":[
		{"mixsongid":"111","hash":"abcdef0123456789abcdef0123456789","name":"A","timelen":1000},
		{"mixsongid":"111","hash":"abcdef0123456789abcdef0123456789","name":"A","timelen":1000}
	],"count":"2","page":1,"pagesize":300,"userid":900001,"listid":2}}`
	c := &fakeClient{responses: [][]byte{[]byte(dup)}}
	s := NewLibrary(st, lib, c)

	songs, err := s.PlaylistTracks(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 1 {
		t.Fatalf("重复 song id 应去重，实际 %d", len(songs))
	}
	offline, err := s.CachedPlaylistTracks("2")
	if err != nil {
		t.Fatal(err)
	}
	if len(offline) != 1 {
		t.Fatalf("缓存重复 song id 应只有一行，实际 %d", len(offline))
	}
}

func TestLibraryPlaylistsRequiresLogin(t *testing.T) {
	st := openStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: [][]byte{[]byte(playlistsJSON)}}
	s := NewLibrary(st, lib, c)

	_, err := s.Playlists(context.Background())
	if err == nil {
		t.Fatal("未登录应报错")
	}
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindAuthentication {
		t.Fatalf("应为 authentication，实际 %v", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("未登录不应发请求，实际 %d", len(c.endpoints))
	}
	if cached, _ := lib.CachedPlaylists(); len(cached) != 0 {
		t.Fatalf("未登录不应写缓存，实际 %d 行", len(cached))
	}
}

func TestLibraryCounts(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"errcode":0,"data":{"list":[{"mixsongid":111,"count":12,"count_text":"12"}]}}`),
		[]byte(`{"abcdef0123456789abcdef0123456789":34}`),
	}}
	s := NewLibrary(st, lib, c)

	counts, err := s.FavoriteCount(context.Background(), 111, 222)
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 1 || counts[0].Count == nil || *counts[0].Count != 12 {
		t.Fatalf("收藏数不符: %+v", counts)
	}
	if ep := c.endpoints[0]; ep.Params["mixsongids"] != "111,222" ||
		ep.Path != "/count/v1/audio/mget_collect" {
		t.Fatalf("收藏数端点不符: %+v", ep)
	}

	n, err := s.CommentCount(context.Background(), "abcdef0123456789abcdef0123456789")
	if err != nil {
		t.Fatal(err)
	}
	if n == nil || *n != 34 {
		t.Fatalf("评论数不符: %v", n)
	}
	if ep := c.endpoints[1]; ep.Params["hash"] != "abcdef0123456789abcdef0123456789" ||
		ep.Router != "sum.comment.service.kugou.com" || ep.Origin == "" {
		t.Fatalf("评论数端点不符: %+v", ep)
	}
}

// tracksPage 构造一页 playlist_track_all_new 响应；id 从 start 递增，便于断言分页。
func tracksPage(t *testing.T, start, count int, total uint64, page uint32) []byte {
	t.Helper()
	items := make([]map[string]any, 0, count)
	for i := 0; i < count; i++ {
		id := start + i
		items = append(items, map[string]any{
			"mixsongid": fmt.Sprintf("%d", id),
			"hash":      fmt.Sprintf("%032d", id),
			"name":      fmt.Sprintf("第%d首", id),
			"timelen":   1000,
			"album_id":  "222",
		})
	}
	raw, err := json.Marshal(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{
			"info": items, "count": total, "page": page, "pagesize": 300,
			"userid": 900001, "listid": 2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestLibraryPlaylistTracksPagesUntilTotal(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: [][]byte{
		tracksPage(t, 0, 300, 301, 1),
		tracksPage(t, 300, 1, 301, 2),
	}}
	s := NewLibrary(st, lib, c)

	songs, err := s.PlaylistTracks(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 301 || songs[0].ID != "0" || songs[300].ID != "300" {
		t.Fatalf("分页收口不符: len=%d first=%s last=%s", len(songs), songs[0].ID, songs[300].ID)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("301 首应分两页请求，实际 %d 次", len(c.endpoints))
	}
	offline, err := s.CachedPlaylistTracks("2")
	if err != nil {
		t.Fatal(err)
	}
	if len(offline) != 301 {
		t.Fatalf("缓存曲目=%d, want 301", len(offline))
	}
}
