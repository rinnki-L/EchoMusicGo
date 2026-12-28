package store

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"probe/domain"
)

// TestOpenLibraryRealPageCorruptionQuarantined 用真实 SQLite 页损坏（改坏 B-tree
// 页头）验证 quick_check 能识别并触发隔离，而不是只有随机垃圾字节一种形态。
func TestOpenLibraryRealPageCorruptionQuarantined(t *testing.T) {
	dir := t.TempDir()
	lib, _, err := OpenLibraryWithNotice(dir)
	if err != nil {
		t.Fatal(err)
	}
	songs := make([]domain.SongSummary, 0, 1200)
	for i := 0; i < 1200; i++ {
		songs = append(songs, domain.SongSummary{
			ID:    fmt.Sprintf("song-%04d", i),
			Title: strings.Repeat(fmt.Sprintf("%04d-", i), 80),
		})
	}
	if err := lib.UpsertSongs(songs); err != nil {
		t.Fatalf("填充资料库失败: %v", err)
	}
	if _, err := lib.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, LibraryFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 3*4096 {
		t.Fatalf("数据库文件太小，无法覆盖真实页损坏: %d", len(data))
	}
	// SQLite 头 16..17 是页大小；1 表示 65536。
	pageSize := int(binary.BigEndian.Uint16(data[16:18]))
	if pageSize == 1 {
		pageSize = 65536
	}
	if len(data) < 3*pageSize {
		t.Fatalf("数据库页数不足: size=%d page=%d", len(data), pageSize)
	}
	// 改坏第 2 页的 B-tree 页头，quick_check 会返回非 ok 的页错误。
	data[pageSize] = 0xFF
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	rebuilt, notice, err := OpenLibraryWithNotice(dir)
	if err != nil {
		t.Fatalf("真实页损坏应隔离重建而非报错: %v", err)
	}
	t.Cleanup(func() { rebuilt.Close() })
	if notice == "" {
		t.Fatal("真实页损坏应返回隔离提示")
	}
	quarantined := findQuarantine(t, dir)
	var mainName string
	for _, name := range quarantined {
		if !strings.HasSuffix(name, "-wal") && !strings.HasSuffix(name, "-shm") && !strings.HasSuffix(name, "-journal") {
			mainName = name
		}
	}
	if mainName == "" {
		t.Fatalf("应存在主库隔离文件，实得 %v", quarantined)
	}
	got, err := os.ReadFile(filepath.Join(dir, mainName))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(data) || got[pageSize] != 0xFF {
		t.Fatal("隔离文件应保留被改坏的真实页字节")
	}
	var version int
	if err := rebuilt.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != librarySchemaVersion {
		t.Fatalf("重建库 user_version=%d, want %d", version, librarySchemaVersion)
	}
}

// TestOpenLibraryLockConflictDoesNotQuarantine 模拟另一个进程持有排他锁：
// 打开应报错交给上层降级内存库，绝不能隔离仍健康的原文件。
func TestOpenLibraryLockConflictDoesNotQuarantine(t *testing.T) {
	dir := t.TempDir()
	lib, _, err := OpenLibraryWithNotice(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.UpsertSongs([]domain.SongSummary{{ID: "keep", Title: "别删"}}); err != nil {
		t.Fatal(err)
	}
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, LibraryFileName)

	holder, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	holder.SetMaxOpenConns(1)
	ctx := context.Background()
	conn, err := holder.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA journal_mode=DELETE`); err != nil {
		t.Fatalf("切换 rollback journal: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `BEGIN EXCLUSIVE`); err != nil {
		t.Fatalf("获取排他锁: %v", err)
	}
	release := func() {
		_, _ = conn.ExecContext(ctx, `ROLLBACK`)
		_ = conn.Close()
		_ = holder.Close()
	}

	if _, _, err := OpenLibraryWithNotice(dir); err == nil {
		release()
		t.Fatal("数据库被其他连接排他锁定时应返回错误")
	}
	if q := findQuarantine(t, dir); len(q) != 0 {
		release()
		t.Fatalf("锁冲突不应隔离健康库: %v", q)
	}
	if _, err := os.Stat(path); err != nil {
		release()
		t.Fatalf("原库文件不应被移走: %v", err)
	}
	release()

	reopened, notice, err := OpenLibraryWithNotice(dir)
	if err != nil {
		t.Fatalf("锁释放后应可打开: %v", err)
	}
	t.Cleanup(func() { reopened.Close() })
	if notice != "" {
		t.Fatalf("锁冲突不应留下隔离提示: %q", notice)
	}
	var n int
	if err := reopened.db.QueryRow(`SELECT COUNT(*) FROM songs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("原数据应保留，songs=%d", n)
	}
}

// TestOpenLibraryReadOnlyDoesNotQuarantine 覆盖只读错误（SQLITE_READONLY）：
// 不是损坏，不能被隔离。
func TestOpenLibraryReadOnlyDoesNotQuarantine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LibraryFileName)
	if err := os.WriteFile(path, nil, 0o400); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenLibraryWithNotice(dir); err == nil {
		t.Fatal("只读且未初始化的库应返回错误")
	}
	if q := findQuarantine(t, dir); len(q) != 0 {
		t.Fatalf("只读错误不应隔离: %v", q)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("原文件应保留: %v", err)
	}
	// 恢复可写后应能正常创建空库，证明此前只是打开失败而非损坏。
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	lib, notice, err := OpenLibraryWithNotice(dir)
	if err != nil {
		t.Fatalf("恢复可写后应可打开: %v", err)
	}
	t.Cleanup(func() { lib.Close() })
	if notice != "" {
		t.Fatalf("不应有隔离提示: %q", notice)
	}
}

// TestQuarantineLibrarySidecarFailureRollsBack 注入 sidecar 改名失败，验证
// 主库已移动时能回滚，不留下半隔离状态。
func TestQuarantineLibrarySidecarFailureRollsBack(t *testing.T) {
	for _, failSuffix := range []string{"-wal", "-shm", "-journal"} {
		t.Run(failSuffix, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, LibraryFileName)
			want := map[string]string{
				path:              "main",
				path + "-wal":     "wal",
				path + "-shm":     "shm",
				path + "-journal": "journal",
			}
			for name, body := range want {
				if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			injected := errors.New("injected rename failure")
			target, err := quarantineLibraryWith(path, func(oldpath, newpath string) error {
				if oldpath == path+failSuffix {
					return injected
				}
				return os.Rename(oldpath, newpath)
			})
			if err == nil || !errors.Is(err, injected) {
				t.Fatalf("应返回注入的改名错误，得 target=%q err=%v", target, err)
			}
			if target != "" {
				t.Fatalf("失败时不应返回隔离目标: %q", target)
			}
			if q := findQuarantine(t, dir); len(q) != 0 {
				t.Fatalf("回滚后不应遗留隔离文件: %v", q)
			}
			for name, body := range want {
				got, readErr := os.ReadFile(name)
				if readErr != nil {
					t.Fatalf("%s 应已回滚: %v", name, readErr)
				}
				if string(got) != body {
					t.Fatalf("%s 内容=%q, want %q", name, got, body)
				}
			}
		})
	}
}
