package services

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

// publicTracksPage 构造一页 playlist_track_all（公开歌单）响应。
// collecttime 从 1000 递增，用于断言收藏时间透传。
func publicTracksPage(t *testing.T, start, count int, total uint64) []byte {
	t.Helper()
	songs := make([]map[string]any, 0, count)
	for i := 0; i < count; i++ {
		id := start + i
		songs = append(songs, map[string]any{
			"mixsongid":   fmt.Sprintf("%d", id),
			"hash":        fmt.Sprintf("%032d", id),
			"name":        fmt.Sprintf("第%d首", id),
			"timelen":     1000,
			"album_id":    "222",
			"fileid":      id + 9000,
			"collecttime": 1000 + id,
		})
	}
	raw, err := json.Marshal(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"songs": songs, "count": total},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// 收藏歌单走公开端点：带 collected_at_seconds / file_id，且不改 SQLite 曲目索引。
func TestLibraryCollectedPlaylistTracksUsesPublicEndpoint(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: [][]byte{publicTracksPage(t, 0, 2, 2)}}
	s := NewLibrary(st, lib, c)

	entries, err := s.CollectedPlaylistTracks(context.Background(), "collection_3_1_11_0")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("收藏歌单应读到 2 首，实际 %d", len(entries))
	}
	if entries[0].Song.ID != "0" || entries[0].CollectedAt != 1000 || entries[0].FileID != 9000 {
		t.Fatalf("条目字段不符: %+v", entries[0])
	}
	ep := c.endpoints[0]
	if ep.Path != "/pubsongs/v2/get_other_list_file_nofilt" ||
		ep.Params["global_collection_id"] != "collection_3_1_11_0" ||
		ep.Params["pagesize"] != fmt.Sprint(libraryPublicTrackPageSize) {
		t.Fatalf("公开歌单端点不符: %+v", ep)
	}
	// 收藏歌单的云端顺序与自建不同源，不写本地曲目索引。
	offline, err := s.CachedPlaylistTracks("11")
	if err != nil {
		t.Fatal(err)
	}
	if len(offline) != 0 {
		t.Fatalf("收藏歌单不应写本地曲目索引，实际 %d", len(offline))
	}
}

func TestLibraryCollectedPlaylistTracksDedupesAndKeepsFirstTime(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	raw, err := json.Marshal(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{
			"songs": []any{
				map[string]any{"mixsongid": "1", "hash": fmt.Sprintf("%032d", 1), "name": "A", "timelen": 1000, "collecttime": 50},
				map[string]any{"mixsongid": "1", "hash": fmt.Sprintf("%032d", 1), "name": "A", "timelen": 1000, "collecttime": 99},
				map[string]any{"mixsongid": "", "hash": "", "name": "空 ID"},
				map[string]any{"mixsongid": "2", "hash": fmt.Sprintf("%032d", 2), "name": "B", "timelen": 1000, "collecttime": 10},
			},
			"count": 4,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := NewLibrary(st, lib, &fakeClient{responses: [][]byte{raw}})

	entries, err := s.CollectedPlaylistTracks(context.Background(), "gid")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Song.ID != "1" || entries[0].CollectedAt != 50 || entries[1].Song.ID != "2" {
		t.Fatalf("去重/保留首次收藏时间不符: %+v", entries)
	}
}

func TestLibraryCollectedPlaylistTracksRequiresGlobalID(t *testing.T) {
	st := loggedInStore(t)
	s := NewLibrary(st, openLibrary(t), &fakeClient{})
	if _, err := s.CollectedPlaylistTracks(context.Background(), "  "); err == nil {
		t.Fatal("空公开标识应报输入错误")
	}
}

func TestLibraryCollectedPlaylistTracksPagesUntilTotal(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: [][]byte{
		publicTracksPage(t, 0, 200, 201),
		publicTracksPage(t, 200, 1, 201),
	}}
	s := NewLibrary(st, lib, c)

	entries, err := s.CollectedPlaylistTracks(context.Background(), "gid")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 201 || entries[0].Song.ID != "0" || entries[200].Song.ID != "200" {
		t.Fatalf("分页收口不符: len=%d", len(entries))
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("201 首应分两页请求，实际 %d 次", len(c.endpoints))
	}
}
