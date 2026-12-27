package embeddedcover

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestCache(t *testing.T, limits Limits) (*Cache, string) {
	t.Helper()
	dir := t.TempDir()
	c, err := New(dir, limits)
	if err != nil {
		t.Fatal(err)
	}
	return c, dir
}

func countCacheFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && validFile(e.Name()) {
			n++
		}
	}
	return n
}

func TestCachePutLookup(t *testing.T) {
	c, dir := newTestCache(t, DefaultLimits())
	pic := pngBytes(50)
	path, err := c.Put([]string{"song:1", "album:1"}, pic)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != dir {
		t.Fatalf("落盘路径不在缓存目录：%s", path)
	}
	if data, _ := os.ReadFile(path); !equalBytes(data, pic) {
		t.Fatal("落盘内容不符")
	}
	got, ok := c.Lookup([]string{"album:1"})
	if !ok || got != path {
		t.Fatalf("Lookup 命中失败：%q %v", got, ok)
	}
	if _, ok := c.Lookup([]string{"unknown"}); ok {
		t.Fatal("未知标识不应命中")
	}
	// 重新打开缓存应能加载索引并命中。
	c2, err := New(dir, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got2, ok := c2.Lookup([]string{"song:1"}); !ok || got2 != path {
		t.Fatalf("重建缓存后命中失败：%q %v", got2, ok)
	}
}

func TestCacheScopeIsolation(t *testing.T) {
	c, _ := newTestCache(t, DefaultLimits())
	if _, err := c.Put([]string{"song:1"}, pngBytes(20)); err != nil {
		t.Fatal(err)
	}
	c.SetScope("accountA")
	if _, ok := c.Lookup([]string{"song:1"}); ok {
		t.Fatal("换作用域后不应命中旧记录")
	}
	if _, err := c.Put([]string{"song:1"}, jpgBytes(20)); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Lookup([]string{"song:1"}); !ok {
		t.Fatal("新作用域应能命中")
	}
}

func TestCacheEvictByEntries(t *testing.T) {
	limits := DefaultLimits()
	limits.Entries = 2
	c, dir := newTestCache(t, limits)
	for i := 0; i < 5; i++ {
		data := pngBytes(10 + i)
		data[len(data)-1] = byte(i) // 保证内容不同 -> 不同文件名
		// 加一个变化的头部让 sha 不同（pngBytes 已按 n 区分，这里再区分 i）。
		data[11] = byte(i)
		if _, err := c.Put([]string{"song:" + string(rune('a'+i))}, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	if n := countCacheFiles(t, dir); n != 2 {
		t.Fatalf("条目上限后文件数=%d，期望 2", n)
	}
}

func TestCacheEvictByBytes(t *testing.T) {
	limits := DefaultLimits()
	limits.Bytes = 100
	limits.FileBytes = 80
	c, dir := newTestCache(t, limits)
	for i := 0; i < 3; i++ {
		data := pngBytes(40)
		data[11] = byte(i)
		if _, err := c.Put([]string{"song:" + string(rune('a'+i))}, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	// 每张约 52 字节，100 上限最多放 1 张（2 张 >100）。
	if n := countCacheFiles(t, dir); n > 1 {
		t.Fatalf("容量上限后文件数=%d，期望 <=1", n)
	}
}

func TestCacheEvictByAge(t *testing.T) {
	limits := DefaultLimits()
	limits.Age = 50 * time.Millisecond
	c, dir := newTestCache(t, limits)
	data := pngBytes(10)
	if _, err := c.Put([]string{"song:1"}, data); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	if n := countCacheFiles(t, dir); n != 0 {
		t.Fatalf("过期后文件数=%d，期望 0", n)
	}
	if _, ok := c.Lookup([]string{"song:1"}); ok {
		t.Fatal("过期记录不应命中")
	}
}

func TestCacheRemovesOrphans(t *testing.T) {
	c, dir := newTestCache(t, DefaultLimits())
	// 造一个符合命名但不在索引里的孤立文件。
	orphan := filepath.Join(dir, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.png")
	if err := os.WriteFile(orphan, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.Sweep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("孤立文件应被删除：%v", err)
	}
}

func TestStoreFromAudio(t *testing.T) {
	c, _ := newTestCache(t, DefaultLimits())
	dir := t.TempDir()
	audio := filepath.Join(dir, "track.flac")
	if err := os.WriteFile(audio, buildFLAC(pngBytes(30), 3), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := c.StoreFromAudio([]string{"local:track"}, audio)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Lookup([]string{"local:track"}); !ok || path == "" {
		t.Fatal("音频内嵌封面未进缓存")
	}
}

func TestCacheRejectsBadData(t *testing.T) {
	c, _ := newTestCache(t, DefaultLimits())
	if _, err := c.Put([]string{"x"}, nil); !errors.Is(err, ErrNoCover) {
		t.Errorf("空数据应报 ErrNoCover：%v", err)
	}
	if _, err := c.Put([]string{"x"}, []byte("not-an-image")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("非图片应报 ErrUnsupported：%v", err)
	}
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
