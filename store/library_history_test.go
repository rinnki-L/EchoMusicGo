package store

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"probe/domain"
)

func TestSongsByIDsReturnsFoundAndSkipsMissing(t *testing.T) {
	lib := openTempLibrary(t)
	if err := lib.UpsertSongs([]domain.SongSummary{song("1", "一"), song("2", "二")}); err != nil {
		t.Fatal(err)
	}

	got, err := lib.SongsByIDs([]string{"1", "2", "missing", "", "1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("SongsByIDs 命中 %d 首，want 2（missing/空串应跳过，重复 ID 去重）", len(got))
	}
	if s := got["1"]; s.Title != "一" || s.Hash != "hash-1" || s.CoverURL != "http://img/1" {
		t.Fatalf("歌曲字段不符: %+v", s)
	}
	if _, ok := got["missing"]; ok {
		t.Fatal("不存在的 ID 不应出现在结果里")
	}

	// 空输入返回空映射而非报错。
	empty, err := lib.SongsByIDs(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("空输入应返回空映射，实际 %d", len(empty))
	}
}

func TestSongsByIDsHandlesManyIDs(t *testing.T) {
	lib := openTempLibrary(t)
	// 超过单块 400 的上限，确认分块查询收全。
	const n = 450
	songs := make([]domain.SongSummary, 0, n)
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := "s" + strconv.Itoa(i)
		songs = append(songs, song(id, "歌"+strconv.Itoa(i)))
		ids = append(ids, id)
	}
	if err := lib.UpsertSongs(songs); err != nil {
		t.Fatal(err)
	}
	got, err := lib.SongsByIDs(ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != n {
		t.Fatalf("SongsByIDs 命中 %d，want %d", len(got), n)
	}
}

func TestClearPlayHistory(t *testing.T) {
	lib := openTempLibrary(t)
	base := time.Unix(1_700_000_000, 0)
	for i, id := range []string{"a", "b", "c"} {
		if err := lib.RecordPlay(id, base.Add(time.Duration(i)*time.Second), "queue"); err != nil {
			t.Fatal(err)
		}
	}
	if n := countRows(t, lib, `SELECT COUNT(*) FROM play_history`); n != 3 {
		t.Fatalf("清空前 history=%d, want 3", n)
	}

	if err := lib.ClearPlayHistory(); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, lib, `SELECT COUNT(*) FROM play_history`); n != 0 {
		t.Fatalf("清空后 history=%d, want 0", n)
	}
	// 重复清空是幂等的。
	if err := lib.ClearPlayHistory(); err != nil {
		t.Fatalf("重复清空不应报错: %v", err)
	}
}

func TestClearAndSongsByIDsNilGuard(t *testing.T) {
	var lib *Library
	if err := lib.ClearPlayHistory(); !errors.Is(err, errNilStore) {
		t.Fatalf("零值 Library.ClearPlayHistory 应返回 errNilStore，得到 %v", err)
	}
	if _, err := lib.SongsByIDs([]string{"1"}); !errors.Is(err, errNilStore) {
		t.Fatalf("零值 Library.SongsByIDs 应返回 errNilStore，得到 %v", err)
	}
}
