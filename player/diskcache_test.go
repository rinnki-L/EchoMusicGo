package player

import (
	"bytes"
	"context"
	"io"
	"testing"
)

func TestDiskCachePutGetClear(t *testing.T) {
	c, err := NewDiskCache(t.TempDir(), 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	c.Put("a#0", []byte("hello"))
	got, ok := c.Get("a#0", 5)
	if !ok || string(got) != "hello" {
		t.Fatalf("get=%q ok=%v", got, ok)
	}
	if c.Size() != 5 {
		t.Fatalf("size=%d", c.Size())
	}
	// 长度不符按 miss 并删除。
	if _, ok := c.Get("a#0", 999); ok {
		t.Fatal("length mismatch should miss")
	}
	c.Put("b#1", []byte("world"))
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if c.Size() != 0 {
		t.Fatalf("after clear size=%d", c.Size())
	}
	if _, ok := c.Get("b#1", 5); ok {
		t.Fatal("cleared entry should miss")
	}
}

func TestDiskCacheEvictsLRU(t *testing.T) {
	c, err := NewDiskCache(t.TempDir(), 20)
	if err != nil {
		t.Fatal(err)
	}
	c.Put("a", make([]byte, 10))
	c.Put("b", make([]byte, 10))
	// 再放 10 字节会超上限，淘汰最久未用的 a。
	c.Put("c", make([]byte, 10))
	if _, ok := c.Get("a", 10); ok {
		t.Fatal("a should be evicted")
	}
	if _, ok := c.Get("c", 10); !ok {
		t.Fatal("c should be present")
	}
	if c.Size() > 20 {
		t.Fatalf("size over limit: %d", c.Size())
	}
}

func TestCacheScopeStripsQuery(t *testing.T) {
	a := cacheScope("https://cdn.kugou.com/20240101/abcdef/abcdef.mp3?sign=1")
	b := cacheScope("https://cdn.kugou.com/20240101/abcdef/abcdef.mp3?sign=2")
	if a != b {
		t.Fatalf("scope differs: %q vs %q", a, b)
	}
}

func TestRangeStreamUsesDiskCache(t *testing.T) {
	data := patternData(4 << 20)
	srv, log := newRangeServer(t, data)
	cache, err := NewDiskCache(t.TempDir(), 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	blockStart := int64(3 * streamBlockSize)

	// 第一次：读块 3，应回源一次并回填缓存。
	ctx, cancel := context.WithCancel(context.Background())
	st, err := openURLWithCache(ctx, srv.URL, nil, cache)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Seek(blockStart, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 100)
	if _, err := io.ReadFull(st, buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf, data[blockStart:blockStart+100]) {
		t.Fatal("first read mismatch")
	}
	st.Close()
	cancel()
	if n := log.countStart(blockStart); n != 1 {
		t.Fatalf("first read should fetch block once, got %d", n)
	}

	// 第二次：同一块应从磁盘缓存命中，不再回源。
	ctx2, cancel2 := context.WithCancel(context.Background())
	st2, err := openURLWithCache(ctx2, srv.URL, nil, cache)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st2.Seek(blockStart, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	buf2 := make([]byte, 100)
	if _, err := io.ReadFull(st2, buf2); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf2, data[blockStart:blockStart+100]) {
		t.Fatal("cached read mismatch")
	}
	st2.Close()
	cancel2()
	if n := log.countStart(blockStart); n != 1 {
		t.Fatalf("second read should hit cache (no extra fetch), got %d", n)
	}
}
