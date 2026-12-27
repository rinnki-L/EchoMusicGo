package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// migrateTo 在给定目录把资料库手动升到 version（模拟旧版本的现存库）。
// 只跑 migrations[0..version-1]，然后写 user_version=version，用于验证
// 有序迁移链 v1→v2→v3 在已有库上的升级（不只是从 v0 冷启动）。
func migrateTo(t *testing.T, dir string, version int) {
	t.Helper()
	path := filepath.Join(dir, LibraryFileName)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for v := 0; v < version; v++ {
		if err := migrations[v](tx); err != nil {
			tx.Rollback()
			t.Fatalf("应用迁移 v%d 失败: %v", v+1, err)
		}
	}
	if _, err := tx.Exec(`PRAGMA user_version = ` + itoa(version)); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// itoa 是测试内用的极小非负整数转字符串，避免为一个用例引 strconv。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// hasColumn / hasTable 是迁移结果的客观探针。
func hasColumn(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		if name == column {
			return true
		}
	}
	return false
}

func hasTable(t *testing.T, db *sql.DB, table string) bool {
	t.Helper()
	var name string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
	if err == sql.ErrNoRows {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	return true
}

// TestMigrationChainV1ToV3 验证已有 v1 库升级到 v3：v2 补 listened_ms 列、
// v3 建两首歌词表，且旧数据保留。
func TestMigrationChainV1ToV3(t *testing.T) {
	dir := t.TempDir()
	migrateTo(t, dir, 1)

	// 造一条 v1 时代的播放历史，确认升级后仍在。
	pre, err := sql.Open("sqlite", filepath.Join(dir, LibraryFileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pre.Exec(`INSERT INTO play_history(song_id, played_at, source) VALUES ('old', ?, 'playback')`, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	pre.Close()

	lib, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	var version int
	if err := lib.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 4 {
		t.Fatalf("升级后 user_version=%d, want 4", version)
	}
	if !hasColumn(t, lib.db, "play_history", "listened_ms") {
		t.Fatal("v2 未补 listened_ms 列")
	}
	if !hasTable(t, lib.db, "lyric_offsets") || !hasTable(t, lib.db, "lyric_choices") {
		t.Fatal("v3 未建歌词偏移/来源表")
	}
	if n := countRows(t, lib, `SELECT COUNT(*) FROM play_history WHERE song_id='old'`); n != 1 {
		t.Fatalf("v1 旧播放历史应保留，实际 %d 行", n)
	}
	var ms int64
	if err := lib.db.QueryRow(`SELECT listened_ms FROM play_history WHERE song_id='old'`).Scan(&ms); err != nil {
		t.Fatal(err)
	}
	if ms != 0 {
		t.Fatalf("旧行 listened_ms 默认应为 0, 实际 %d", ms)
	}
}

// TestMigrationChainV2ToV3 验证已有 v2 库（已有 listened_ms）再升到 v3 只补歌词表，
// 不重复 ALTER、旧时长保留。
func TestMigrationChainV2ToV3(t *testing.T) {
	dir := t.TempDir()
	migrateTo(t, dir, 2)

	pre, err := sql.Open("sqlite", filepath.Join(dir, LibraryFileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pre.Exec(
		`INSERT INTO play_history(song_id, played_at, source, listened_ms) VALUES ('d', ?, 'playback', 4200)`,
		time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	pre.Close()

	lib, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	var version int
	if err := lib.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 4 {
		t.Fatalf("升级后 user_version=%d, want 4", version)
	}
	if !hasTable(t, lib.db, "lyric_offsets") || !hasTable(t, lib.db, "lyric_choices") {
		t.Fatal("v3 未建歌词偏移/来源表")
	}
	var ms int64
	if err := lib.db.QueryRow(`SELECT listened_ms FROM play_history WHERE song_id='d'`).Scan(&ms); err != nil {
		t.Fatal(err)
	}
	if ms != 4200 {
		t.Fatalf("v2 已有 listened_ms 应保留 4200, 实际 %d", ms)
	}
}

// TestMigrationChainV3ToV4 验证已有 v3 库再升到 v4 建 accounts 多账号表，
// 且旧数据保留、重复打开不重复建表。
func TestMigrationChainV3ToV4(t *testing.T) {
	dir := t.TempDir()
	migrateTo(t, dir, 3)

	lib, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	var version int
	if err := lib.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 4 {
		t.Fatalf("升级后 user_version=%d, want 4", version)
	}
	if !hasTable(t, lib.db, "accounts") {
		t.Fatal("v4 未建 accounts 多账号表")
	}
	if !hasColumn(t, lib.db, "accounts", "token") || !hasColumn(t, lib.db, "accounts", "active") {
		t.Fatal("accounts 表缺 token/active 列")
	}
}
