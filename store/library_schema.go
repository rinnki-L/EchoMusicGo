package store

// SQLite 主资料库的建表与迁移。
//
// 迁移约定：PRAGMA user_version 存当前版本号，版本号 = migrations 中已执行
// 的脚本个数。启动时只执行版本号之后的部分，每个脚本单独一个事务，
// 重复打开同一个库不会重复执行（幂等）。
//
// 跨表不声明外键：歌单、曲目、歌曲缓存由不同端点分页拉取，可能以任意顺序
// 落库；用外键会把「曲目先到、歌曲后到」变成失败。foreign_keys=ON 仍然开启，
// 为将来真正需要级联的表留出语义。

import (
	"database/sql"
	"fmt"
)

// librarySchemaVersion 是当前程序支持的最高版本。
//
// v1 建基础表；v2 给 play_history 补 listened_ms（听歌时长账本，t4）；v3 建
// 歌词偏移与歌词来源选择两表（t2）。两条迁移各自只管自己的特性，顺序固定。
const librarySchemaVersion = 3

// migrations 按版本顺序排列：migrations[0] 把库从 v0 升到 v1。
var migrations = []func(*sql.Tx) error{
	migrateV1,
	migrateV2,
	migrateV3,
}

// migrateV2 给播放历史补列 listened_ms（听歌时长账本，毫秒，默认 0）。
//
// 为什么放在 play_history 行上：一行 = 一次起播，play_count 直接取行数，
// listened_ms 记录这次播放实际听了多久；两者一起就能算「周/全部」的次数与
// 时长。口径见 stats.go 顶部与 AddPlayedDuration 的注释。
func migrateV2(tx *sql.Tx) error {
	if _, err := tx.Exec(
		`ALTER TABLE play_history ADD COLUMN listened_ms INTEGER NOT NULL DEFAULT 0`,
	); err != nil {
		return libErr("store: 无法升级资料库（listened_ms）", err)
	}
	return nil
}

func migrateV1(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS songs (
			id          TEXT PRIMARY KEY,
			hash        TEXT NOT NULL DEFAULT '',
			title       TEXT NOT NULL DEFAULT '',
			artists     TEXT NOT NULL DEFAULT '[]',
			album_id    TEXT NOT NULL DEFAULT '',
			album_title TEXT,
			duration_ms INTEGER,
			cover_url   TEXT NOT NULL DEFAULT '',
			updated_at  INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS playlists (
			id         TEXT PRIMARY KEY,
			title      TEXT NOT NULL DEFAULT '',
			cover_url  TEXT NOT NULL DEFAULT '',
			song_count INTEGER,
			kind       TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS playlist_tracks (
			playlist_id TEXT NOT NULL,
			song_id     TEXT NOT NULL,
			sort_index  INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (playlist_id, song_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_playlist_tracks_order
			ON playlist_tracks(playlist_id, sort_index)`,
		`CREATE TABLE IF NOT EXISTS play_history (
			id        INTEGER PRIMARY KEY AUTOINCREMENT,
			song_id   TEXT NOT NULL,
			played_at INTEGER NOT NULL,
			source    TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_play_history_song_time
			ON play_history(song_id, played_at DESC)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(stmt); err != nil {
			return libErr("store: 无法创建资料库表", err)
		}
	}
	return nil
}

// migrateV3 建两首歌词语义表：
//   - lyric_offsets：单曲歌词偏移（按 song_id 保存 offset_ms，毫秒，±1h）。
//   - lyric_choices：单曲歌词来源选择（记住用户为每首歌选的候选）。
func migrateV3(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS lyric_offsets (
			song_id    TEXT PRIMARY KEY,
			offset_ms  INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS lyric_choices (
			song_id    TEXT PRIMARY KEY,
			source_id  TEXT NOT NULL DEFAULT '',
			access_key TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(stmt); err != nil {
			return libErr("store: 无法创建资料库表", err)
		}
	}
	return nil
}

// applyMigrations 读取 user_version，顺序执行未应用的脚本。
func applyMigrations(db *sql.DB) error {
	var current int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return libErr("store: 无法读取资料库版本", err)
	}
	if current > librarySchemaVersion {
		return libErr(fmt.Sprintf("store: 资料库版本 %d 高于程序支持的 %d", current, librarySchemaVersion), nil)
	}
	for version := current; version < librarySchemaVersion; version++ {
		tx, err := db.Begin()
		if err != nil {
			return libErr("store: 无法开始资料库迁移", err)
		}
		if err := migrations[version](tx); err != nil {
			tx.Rollback()
			return err
		}
		// PRAGMA 不支持参数占位符；version+1 是内部常量，不来自用户输入。
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, version+1)); err != nil {
			tx.Rollback()
			return libErr("store: 无法更新资料库版本", err)
		}
		if err := tx.Commit(); err != nil {
			return libErr("store: 无法提交资料库迁移", err)
		}
	}
	return nil
}
