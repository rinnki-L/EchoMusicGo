package player

// 扫描已有缓存后必须按上限淘汰一次：否则进程重启后目录里残留的块即使超过
// 上限也不会被清理，直到下次 Put 触发。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewDiskCacheEvictsExistingOverLimit(t *testing.T) {
	dir := t.TempDir()
	// 预置三个 10 字节块，共 30 字节，超过上限 20。
	for _, n := range []string{"ra.blk", "rb.blk", "rc.blk"} {
		if err := os.WriteFile(filepath.Join(dir, n), make([]byte, 10), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	c, err := NewDiskCache(dir, 20)
	if err != nil {
		t.Fatal(err)
	}
	if c.Size() > 20 {
		t.Fatalf("扫描后未淘汰到上限：size=%d > max=20", c.Size())
	}

	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	cnt := 0
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".blk") {
			cnt++
		}
	}
	if cnt != 2 {
		t.Fatalf(".blk 文件数=%d，想要 2（20B 上限下应淘汰一个 10B 块）", cnt)
	}
}
