package store

import (
	"runtime"
	"testing"
)

func allocBytes(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// 防的回归：批量写歌从单事务 prepared statement 退化成逐条开事务/重复建语句，
// 500 首的分配量会从亚 MB 级涨到数十 MB。
func TestLibraryBulkUpsertMemoryBounded(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	songs := benchSongs(500)
	if got := allocBytes(func() {
		if err := lib.UpsertSongs(songs); err != nil {
			t.Fatal(err)
		}
	}); got > 8<<20 {
		t.Fatalf("500 首 upsert 单次分配 %d B，期望 ≤ 8 MiB（200 首实测约 184 KiB）", got)
	}
	if n := countRows(t, lib, `SELECT COUNT(*) FROM songs`); n != 500 {
		t.Fatalf("songs=%d want 500", n)
	}
}
