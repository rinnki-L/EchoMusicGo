package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"probe/domain"
)

// corruptBytes 是一段绝不是合法 SQLite 文件的字节（含 SQLite 头前缀之外的
// 垃圾，确保 quick_check 会失败而不是被当成空库）。
var corruptBytes = []byte("this is not a sqlite database\x00\x01\x02garbage-garbage-garbage")

// findQuarantine 返回目录下所有 library.db.corrupt-* 文件名（含 -wal/-shm）。
func findQuarantine(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), LibraryFileName+".corrupt-") {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestOpenLibraryCorruptionQuarantinedAndRebuilt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LibraryFileName)
	if err := os.WriteFile(path, corruptBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	// 同时放上伪 -wal/-shm/-journal；SQLite 打开损坏库时可能自行清理它们，
	// 所以这里只断言主文件一定被隔离、且重建后库可用（sidecar 的隔离由下一个用例直测）。
	_ = os.WriteFile(path+"-wal", []byte("corrupt-wal"), 0o600)
	_ = os.WriteFile(path+"-shm", []byte("corrupt-shm"), 0o600)
	_ = os.WriteFile(path+"-journal", []byte("corrupt-journal"), 0o600)

	lib, notice, err := OpenLibraryWithNotice(dir)
	if err != nil {
		t.Fatalf("损坏库应自愈而非报错: %v", err)
	}
	t.Cleanup(func() { lib.Close() })

	if notice == "" {
		t.Fatal("损坏自愈应返回非空提示")
	}
	if lib.Notice() != notice {
		t.Fatalf("Notice()=%q, want %q", lib.Notice(), notice)
	}
	// 提示里不应泄露目录路径（只带文件名）。
	if strings.Contains(notice, dir) {
		t.Fatalf("提示不应包含目录路径: %q", notice)
	}

	// 主损坏文件必须存在隔离副本，且保留了原始损坏字节。
	all := findQuarantine(t, dir)
	var mainQuarantine string
	for _, name := range all {
		if !strings.HasSuffix(name, "-wal") && !strings.HasSuffix(name, "-shm") && !strings.HasSuffix(name, "-journal") {
			mainQuarantine = name
		}
	}
	if mainQuarantine == "" {
		t.Fatalf("应有主文件隔离副本，实得 %v", all)
	}
	got, err := os.ReadFile(filepath.Join(dir, mainQuarantine))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(corruptBytes) {
		t.Fatalf("隔离文件内容应为原始损坏字节")
	}
	// 原位置上的 sidecar 不应还是原始损坏字节（要么被 SQLite 清掉，要么被隔离）。
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if data, err := os.ReadFile(path + suffix); err == nil && string(data) == "corrupt"+suffix {
			t.Fatalf("%s 仍是原始损坏字节，未被清理/隔离", suffix)
		}
	}

	// 重建后的库必须可用：迁移到位、可写可读。
	var version int
	if err := lib.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != librarySchemaVersion {
		t.Fatalf("user_version=%d, want %d", version, librarySchemaVersion)
	}
	if err := lib.UpsertSongs([]domain.SongSummary{{ID: "s1", Title: "标题"}}); err != nil {
		t.Fatalf("重建库应可写入: %v", err)
	}
	var n int
	if err := lib.db.QueryRow(`SELECT COUNT(*) FROM songs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("songs 行数=%d, want 1", n)
	}
}

// TestQuarantineLibraryMovesSidecars 直接验证隔离动作会把主文件与
// -wal/-shm/-journal 一起改名（SQLite 打开损坏库时未必留下 sidecar，故单测此函数本身）。
func TestQuarantineLibraryMovesSidecars(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LibraryFileName)
	for _, name := range []string{path, path + "-wal", path + "-shm", path + "-journal"} {
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	target, err := quarantineLibrary(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{path, path + "-wal", path + "-shm", path + "-journal"} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("%s 应已被移走", name)
		}
	}
	for _, name := range []string{target, target + "-wal", target + "-shm", target + "-journal"} {
		if _, err := os.Stat(name); err != nil {
			t.Fatalf("隔离文件 %s 缺失: %v", name, err)
		}
	}
}

// TestOpenLibraryHealthyNoNotice 保证健康库（含全新空库）不被误判为损坏。
func TestOpenLibraryHealthyNoNotice(t *testing.T) {
	dir := t.TempDir()
	lib, notice, err := OpenLibraryWithNotice(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	if notice != "" {
		t.Fatalf("全新库不应有提示，实得 %q", notice)
	}
	if lib.Notice() != "" {
		t.Fatalf("Notice() 应为空，实得 %q", lib.Notice())
	}
	if q := findQuarantine(t, dir); len(q) != 0 {
		t.Fatalf("健康库不应产生隔离文件: %v", q)
	}

	// 再次打开同一健康库也不应提示。
	lib2, notice2, err := OpenLibraryWithNotice(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib2.Close() })
	if notice2 != "" {
		t.Fatalf("重复打开健康库不应有提示，实得 %q", notice2)
	}
}

// TestOpenLibraryTwoValueAdapterStillWorks 保证旧签名 OpenLibrary 仍可用并带 Notice。
func TestOpenLibraryTwoValueAdapterStillWorks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, LibraryFileName), corruptBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	lib, err := OpenLibrary(dir)
	if err != nil {
		t.Fatalf("OpenLibrary 应在损坏时自愈: %v", err)
	}
	t.Cleanup(func() { lib.Close() })
	if lib.Notice() == "" {
		t.Fatal("OpenLibrary 返回的库应带自愈提示")
	}
}

// TestNewInMemoryLibrary 验证降级用的内存库可迁移、可读写。
func TestNewInMemoryLibrary(t *testing.T) {
	lib, err := NewInMemoryLibrary()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	if err := lib.UpsertSongs([]domain.SongSummary{{ID: "m1", Title: "内存"}}); err != nil {
		t.Fatalf("内存库应可写入: %v", err)
	}
	var n int
	if err := lib.db.QueryRow(`SELECT COUNT(*) FROM songs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("songs 行数=%d, want 1", n)
	}
}
