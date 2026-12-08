package store

// 资料库是缓存，内存上界要显式钉住：单连接（避免并发路径各开一份页缓存）、
// 页缓存 1 MiB、不做 mmap。这些只改缓存策略，不改任何读写语义。

import "testing"

func TestLibraryCapsMemory(t *testing.T) {
	lib := openTempLibrary(t)

	if got := lib.db.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("资料库应限制为单连接，实际 MaxOpenConnections=%d", got)
	}
	var cacheSize int
	if err := lib.db.QueryRow(`PRAGMA cache_size`).Scan(&cacheSize); err != nil {
		t.Fatal(err)
	}
	if cacheSize != -1024 {
		t.Fatalf("页缓存应压到 1 MiB（cache_size=-1024），实际 %d", cacheSize)
	}
	var mmap int
	if err := lib.db.QueryRow(`PRAGMA mmap_size`).Scan(&mmap); err != nil {
		t.Fatal(err)
	}
	if mmap != 0 {
		t.Fatalf("资料库不应做 mmap，实际 mmap_size=%d", mmap)
	}
	var mode string
	if err := lib.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("WAL 模式应保持不变，实际 %q", mode)
	}
}
