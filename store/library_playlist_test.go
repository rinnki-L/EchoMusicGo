package store

import "testing"

// 防的回归：歌单缓存 upsert 不更新已有行、批量写入漏行，或读取顺序/空值处理错误。
func TestPlaylistCacheUpsertAndRead(t *testing.T) {
	lib := openTempLibrary(t)
	count := uint32(3)
	if err := lib.UpsertPlaylists([]PlaylistRecord{{ID: "p1", Title: "旧名", CoverURL: "c1", SongCount: &count, Kind: "owned", UpdatedAtUnix: 10}}); err != nil {
		t.Fatal(err)
	}
	if err := lib.UpsertPlaylists([]PlaylistRecord{{ID: "p1", Title: "新名", CoverURL: "c2", Kind: "collected", UpdatedAtUnix: 20}}); err != nil {
		t.Fatal(err)
	}
	if err := lib.UpsertPlaylists([]PlaylistRecord{
		{ID: "p2", Title: "第二", Kind: "owned", UpdatedAtUnix: 30},
		{ID: "", Title: "空 id 应跳过"},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := lib.CachedPlaylists()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("playlists=%+v", got)
	}
	if got[0].ID != "p2" || got[1].ID != "p1" {
		t.Fatalf("应按 updated_at 倒序: %+v", got)
	}
	if got[1].Title != "新名" || got[1].CoverURL != "c2" || got[1].Kind != "collected" || got[1].SongCount != nil {
		t.Fatalf("upsert 未覆盖旧行/空 song_count 处理错误: %+v", got[1])
	}
}

// 防的回归：nil Library 的方法从返回错误退化成 panic。
func TestLibraryNilReceiverErrors(t *testing.T) {
	var lib *Library
	if err := lib.UpsertPlaylists(nil); err == nil {
		t.Fatal("nil library 应报错")
	}
	if _, err := lib.CachedPlaylists(); err == nil {
		t.Fatal("nil library 应报错")
	}
}
