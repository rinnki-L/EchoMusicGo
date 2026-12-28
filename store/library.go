package store

// SQLite 主资料库：歌曲 / 歌单 / 曲目索引 / 播放历史。
//
// 与 JSON 数据集的分工（docs/architecture/06-delivery-plan.md §1.5）：小对象、
// 需要手工查看编辑的配置走 JSON（store.go / preferences.go）；需要按歌单、
// 时间查询、分页、去重的缓存走这里的 SQLite（modernc.org/sqlite，纯 Go）。
//
// 纪律：错误文案只给固定分类，不回显 SQL、库文件路径或凭证。需要排查时用
// errors.Unwrap 取原始 cause（本文件的 libraryError 只负责 Error() 文案）。

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"probe/domain"
)

// LibraryFileName 是资料库文件名（放在 store.Open 的目录里）。
const LibraryFileName = "library.db"

// Library 绑定一个已迁移的 SQLite 资料库；零值不可用，必须用 OpenLibrary。
type Library struct {
	db   *sql.DB
	path string
	// notice 是打开期可展示给用户的提示（如损坏自愈），无异常为空串。
	notice string
}

// libraryError 把错误文案与底层 cause 分开：Error() 只输出固定文案，
// cause 通过 Unwrap 保留给 errors.Is/Unwrap 排查，避免 SQL 与库路径进日志。
type libraryError struct {
	msg   string
	cause error
}

func (e *libraryError) Error() string { return e.msg }

func (e *libraryError) Unwrap() error { return e.cause }

func libErr(msg string, cause error) error {
	return &libraryError{msg: msg, cause: cause}
}

// 资料库连接参数：
//   - busy_timeout 让并发写入等待锁而不是立刻 SQLITE_BUSY；
//   - journal_mode=WAL 允许读与写并行（-wal/-shm 是正常产物）；
//   - foreign_keys=ON 遵循 SQLite 的显式开关，当前表未声明外键；
//   - cache_size=-1024 把页缓存压到 1 MiB，资料库是缓存，宁可变慢一点也不多占；
//   - mmap_size=0 不用内存映射，避免把库页算进常驻。
const libraryDSNSuffix = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)" +
	"&_pragma=foreign_keys(1)&_pragma=cache_size(-1024)&_pragma=mmap_size(0)"

// memoryDSNSuffix 是进程内空库的 DSN 参数。:memory: 不支持 WAL，故只留
// busy_timeout 与 foreign_keys；表结构与正式库一致（同一套迁移）。
const memoryDSNSuffix = "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"

// OpenLibrary 打开（必要时创建并迁移）<dir>/library.db。
// dir 为空时用 DefaultDir()。目录 0700，库文件 0600。重复打开幂等。
//
// 库文件确认损坏时（PRAGMA quick_check 返回非 ok 或 SQLITE_CORRUPT/NOTADB），
// 把原文件连同 -wal/-shm/-journal 改名隔离为 library.db.corrupt-<ts>，重建空库并继续，
// 损坏不再让调用方启动失败。打不开、被锁、IO/权限错误不隔离，按错误上抛
// （services_setup 会降级到进程内空库）。可展示的提示通过 OpenLibraryWithNotice
// 返回，或读 (*Library).Notice()。
func OpenLibrary(dir string) (*Library, error) {
	lib, _, err := OpenLibraryWithNotice(dir)
	return lib, err
}

// OpenLibraryWithNotice 同 OpenLibrary，额外返回可展示的提示（无损坏时为空串）。
func OpenLibraryWithNotice(dir string) (*Library, string, error) {
	if dir == "" {
		var err error
		if dir, err = DefaultDir(); err != nil {
			return nil, "", err
		}
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", libErr("store: 无法创建资料库目录", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, "", libErr("store: 无法访问资料库目录", err)
	}
	if !info.IsDir() {
		return nil, "", libErr("store: 资料库路径不是目录", nil)
	}
	return openLibraryAt(filepath.Join(dir, LibraryFileName))
}

// openLibraryAt 打开指定路径的资料库：先 quick_check 探完整性，损坏则隔离
// 重建；随后迁移、设权限。返回库、可展示提示与错误。
func openLibraryAt(path string) (*Library, string, error) {
	db, err := sql.Open("sqlite", path+libraryDSNSuffix)
	if err != nil {
		return nil, "", libErr("store: 无法打开资料库", err)
	}
	// 资料库是缓存：单连接串行化，避免并发路径各开一份页缓存与一条 WAL 读事务。
	// 页缓存大小由 DSN 的 client cache_size 钉住（见 libraryDSNSuffix）。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	notice := ""
	corrupt, healthErr := libraryHealthy(db)
	if healthErr != nil {
		// 打不开不一定是损坏：SQLITE_BUSY / IOERR / 权限错误等应原样上抛，
		// 由调用方降级内存库，绝不能隔离一个仍然健康的资料库。
		_ = db.Close()
		return nil, "", libErr("store: 无法检查资料库完整性", healthErr)
	}
	if corrupt {
		// 确认损坏：先关连接（把可能残留的 WAL 落盘），再隔离文件、重建空库。
		_ = db.Close()
		quarantined, qerr := quarantineLibrary(path)
		if qerr != nil {
			return nil, "", libErr("store: 资料库损坏且无法隔离", qerr)
		}
		db, err = sql.Open("sqlite", path+libraryDSNSuffix)
		if err != nil {
			return nil, "", libErr("store: 无法重建资料库", err)
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		// 提示里只带文件名，不带目录路径（凭证/路径纪律）。
		notice = "资料库文件损坏，已隔离为 " + filepath.Base(quarantined) + " 并重建空库"
	}

	if err := applyMigrations(db); err != nil {
		db.Close()
		return nil, "", err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		db.Close()
		return nil, "", libErr("store: 无法设置资料库权限", err)
	}
	// WAL/rollback journal 附属文件在首次写入后才出现，权限尽力而为（失败不影响可用性）。
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		_ = os.Chmod(path+suffix, 0o600)
	}
	return &Library{db: db, path: path, notice: notice}, notice, nil
}

// libraryHealthy 用 PRAGMA quick_check 探查库文件完整性。第一个返回值表示
// 是否确认需要隔离重建；第二个返回值是非损坏类错误（连接打不开、SQLITE_BUSY、
// IO 错误、权限错误等），调用方应上抛而不是隔离。
//
// 只有明确的 SQLITE_CORRUPT / SQLITE_NOTADB 错误，或 quick_check 返回任何
// 非 "ok" 行（含 "file is not a database"），才算损坏。
func libraryHealthy(db *sql.DB) (corrupt bool, err error) {
	rows, err := db.Query(`PRAGMA quick_check`)
	if err != nil {
		if isCorruptionError(err) {
			return true, nil
		}
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			if isCorruptionError(err) {
				return true, nil
			}
			return false, err
		}
		if result != "ok" {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		if isCorruptionError(err) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

// isCorruptionError 只认 SQLite 的明确损坏码（含扩展码的主码），不把
// SQLITE_BUSY / SQLITE_IOERR / SQLITE_READONLY / SQLITE_CANTOPEN 当损坏。
func isCorruptionError(err error) bool {
	if err == nil {
		return false
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() & 0xff {
		case sqlite3.SQLITE_CORRUPT, sqlite3.SQLITE_NOTADB:
			return true
		}
		return false
	}
	// database/sql 可能包装非 *sqlite.Error 的驱动错误；只匹配 SQLite 的固定
	// 损坏文案，不匹配任何使用者/路径信息。
	msg := err.Error()
	return strings.Contains(msg, "database disk image is malformed") ||
		strings.Contains(msg, "file is not a database")
}

// quarantineLibrary 把损坏的库文件与 -wal/-shm/-journal 改名隔离，返回主文件的新名。
// 用时间戳后缀，重复时加序号，绝不覆盖已有隔离文件。
func quarantineLibrary(path string) (string, error) {
	return quarantineLibraryWith(path, os.Rename)
}

// quarantineLibraryWith 是 quarantineLibrary 的可注入 rename 版本，便于测试
// sidecar 失败时的回滚。任一文件改名失败都会把已移动的文件按相反顺序移回，
// 保证不会出现「主库已隔离、旧 WAL/journal 留在新库旁」的半隔离状态。
func quarantineLibraryWith(path string, rename func(oldpath, newpath string) error) (target string, err error) {
	base := path + ".corrupt-" + time.Now().Format("20060102-150405")
	target = base
	for i := 1; quarantineTargetExists(target); i++ {
		target = base + "-" + strconv.Itoa(i)
	}
	var moved []string
	rollback := func(cause error) error {
		var errs []error
		errs = append(errs, cause)
		for i := len(moved) - 1; i >= 0; i-- {
			suffix := moved[i]
			if rerr := rename(target+suffix, path+suffix); rerr != nil {
				errs = append(errs, rerr)
			}
		}
		return errors.Join(errs...)
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		src := path + suffix
		if _, statErr := os.Lstat(src); statErr != nil {
			if os.IsNotExist(statErr) {
				continue
			}
			return "", rollback(statErr)
		}
		if renameErr := rename(src, target+suffix); renameErr != nil {
			return "", rollback(renameErr)
		}
		moved = append(moved, suffix)
	}
	return target, nil
}

// quarantineTargetExists 检查隔离目标主文件与 sidecar 是否已存在，避免覆盖
// 历史隔离文件（主文件不存在但同名 sidecar 存在也算占用）。
func quarantineTargetExists(target string) bool {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(target + suffix); err == nil {
			return true
		}
	}
	return false
}

// NewInMemoryLibrary 打开一个进程内空资料库（:memory:），仅用于正式库文件
// 无法打开时的降级启动：数据不落盘、退出即失。表结构与正式库一致。
func NewInMemoryLibrary() (*Library, error) {
	db, err := sql.Open("sqlite", "file::memory:"+memoryDSNSuffix)
	if err != nil {
		return nil, libErr("store: 无法打开内存资料库", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := applyMigrations(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Library{db: db}, nil
}

// Notice 返回打开期可展示给用户的提示（如损坏自愈），无异常为空串。
func (l *Library) Notice() string {
	if l == nil {
		return ""
	}
	return l.notice
}

// Close 关闭资料库。
func (l *Library) Close() error {
	if l == nil || l.db == nil {
		return nil
	}
	if err := l.db.Close(); err != nil {
		return libErr("store: 关闭资料库失败", err)
	}
	return nil
}

// PlaylistRecord 是歌单缓存的写入形态（字段由 services 从端点 DTO 映射）。
type PlaylistRecord struct {
	ID        string
	Title     string
	CoverURL  string
	SongCount *uint32
	Kind      string
	// UpdatedAtUnix 为 0 时用当前时间。
	UpdatedAtUnix int64
}

// PlayRecord 是一条播放历史。
type PlayRecord struct {
	ID       int64
	SongID   string
	PlayedAt time.Time
	Source   string
}

// UpsertSongs 批量写入/更新歌曲元数据（单事务，按 id 去重）。
// 缺少 id 的行无法作为主键，跳过而不是让整批失败。
func (l *Library) UpsertSongs(songs []domain.SongSummary) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	return l.writeTx(func(tx *sql.Tx) error {
		for _, s := range songs {
			if s.ID == "" {
				continue
			}
			if err := upsertSong(tx, s, l.nowUnix()); err != nil {
				return err
			}
		}
		return nil
	}, "store: 无法写入歌曲缓存")
}

// UpsertPlaylists 批量写入/更新歌单（单事务）。
func (l *Library) UpsertPlaylists(playlists []PlaylistRecord) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	return l.writeTx(func(tx *sql.Tx) error {
		for _, p := range playlists {
			if p.ID == "" {
				continue
			}
			at := p.UpdatedAtUnix
			if at == 0 {
				at = l.nowUnix()
			}
			var count any
			if p.SongCount != nil {
				count = int64(*p.SongCount)
			}
			if _, err := tx.Exec(
				`INSERT INTO playlists(id, title, cover_url, song_count, kind, updated_at)
				 VALUES(?, ?, ?, ?, ?, ?)
				 ON CONFLICT(id) DO UPDATE SET
				   title=excluded.title, cover_url=excluded.cover_url,
				   song_count=excluded.song_count, kind=excluded.kind,
				   updated_at=excluded.updated_at`,
				p.ID, p.Title, p.CoverURL, count, p.Kind, at,
			); err != nil {
				return libErr("store: 无法写入歌单缓存", err)
			}
		}
		return nil
	}, "store: 无法写入歌单缓存")
}

// CachedPlaylists 读取缓存的歌单记录（最近更新在前），供离线列表使用。
func (l *Library) CachedPlaylists() ([]PlaylistRecord, error) {
	if l == nil || l.db == nil {
		return nil, errNilStore
	}
	rows, err := l.db.Query(
		`SELECT id, title, cover_url, song_count, kind, updated_at
		   FROM playlists ORDER BY updated_at DESC, id ASC`,
	)
	if err != nil {
		return nil, libErr("store: 无法读取歌单缓存", err)
	}
	defer rows.Close()

	out := make([]PlaylistRecord, 0, 16)
	for rows.Next() {
		var (
			p     PlaylistRecord
			count sql.NullInt64
		)
		if err := rows.Scan(&p.ID, &p.Title, &p.CoverURL, &count, &p.Kind, &p.UpdatedAtUnix); err != nil {
			return nil, libErr("store: 无法读取歌单缓存", err)
		}
		if count.Valid {
			c := count.Int64
			if c < 0 {
				c = 0
			}
			if c > 0xffffffff {
				c = 0xffffffff
			}
			v := uint32(c)
			p.SongCount = &v
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, libErr("store: 无法读取歌单缓存", err)
	}
	return out, nil
}

// ReplacePlaylistTracks 用给定顺序整体替换某歌单的曲目索引：
// 单事务内先删后插，并把歌曲元数据一并 upsert，失败整体回滚，不留半套。
func (l *Library) ReplacePlaylistTracks(playlistID string, songs []domain.SongSummary) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if playlistID == "" {
		return libErr("store: 歌单 ID 无效", nil)
	}
	return l.writeTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM playlist_tracks WHERE playlist_id = ?`, playlistID); err != nil {
			return libErr("store: 无法替换歌单曲目", err)
		}
		at := l.nowUnix()
		for i, s := range songs {
			if s.ID == "" {
				continue
			}
			if err := upsertSong(tx, s, at); err != nil {
				return err
			}
			if _, err := tx.Exec(
				`INSERT INTO playlist_tracks(playlist_id, song_id, sort_index) VALUES(?, ?, ?)
				 ON CONFLICT(playlist_id, song_id) DO NOTHING`,
				playlistID, s.ID, i,
			); err != nil {
				return libErr("store: 无法写入歌单曲目", err)
			}
		}
		return nil
	}, "store: 无法替换歌单曲目")
}

// PlaylistTracks 按缓存顺序读取歌单曲目。
func (l *Library) PlaylistTracks(playlistID string) ([]domain.SongSummary, error) {
	if l == nil || l.db == nil {
		return nil, errNilStore
	}
	rows, err := l.db.Query(
		`SELECT s.id, s.hash, s.title, s.artists, s.album_id, s.album_title,
		        s.duration_ms, s.cover_url
		   FROM playlist_tracks t
		   JOIN songs s ON s.id = t.song_id
		  WHERE t.playlist_id = ?
		  ORDER BY t.sort_index ASC`,
		playlistID,
	)
	if err != nil {
		return nil, libErr("store: 无法读取歌单曲目", err)
	}
	defer rows.Close()
	return scanSongs(rows)
}

// RecordPlay 追加一条播放历史。
func (l *Library) RecordPlay(songID string, playedAt time.Time, source string) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if songID == "" {
		return libErr("store: 歌曲 ID 无效", nil)
	}
	if playedAt.IsZero() {
		playedAt = time.Now()
	}
	if _, err := l.db.Exec(
		`INSERT INTO play_history(song_id, played_at, source) VALUES(?, ?, ?)`,
		songID, playedAt.Unix(), source,
	); err != nil {
		return libErr("store: 无法写入播放历史", err)
	}
	return nil
}

// AddPlayedDuration 给该歌曲最近一条播放历史累加听歌时长（毫秒）。
//
// 计时口径（与 stats.go 的统计口径一致）：
//   - 起播：RecordPlay 写一行（次数 +1，listened_ms=0），这是计数的锚点。
//   - 暂停：播放位置（媒体时间）不再前进，不计入；这里按媒体位置增量回填，
//     不按 wall time，故暂停的时长天然不计。
//   - 切歌 / 退出：调用方用这一曲的媒体播放位置（player.Position）作为本次
//     时长传入；同一曲只更新最近一行，旧记录不动。
//
// 负数按 0 处理；找不到该曲的播放历史时静默忽略（辅助数据，不阻断播放）。
func (l *Library) AddPlayedDuration(songID string, listenedMS int64) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if songID == "" {
		return libErr("store: 歌曲 ID 无效", nil)
	}
	if listenedMS <= 0 {
		return nil
	}
	if _, err := l.db.Exec(
		`UPDATE play_history SET listened_ms = listened_ms + ?
		  WHERE id = (SELECT id FROM play_history WHERE song_id = ? ORDER BY id DESC LIMIT 1)`,
		listenedMS, songID,
	); err != nil {
		return libErr("store: 无法写入听歌时长", err)
	}
	return nil
}

// RecentPlays 按时间倒序返回最近 limit 条播放历史；limit<=0 取 50，上限 500。
func (l *Library) RecentPlays(limit int) ([]PlayRecord, error) {
	if l == nil || l.db == nil {
		return nil, errNilStore
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := l.db.Query(
		`SELECT id, song_id, played_at, source FROM play_history
		  ORDER BY played_at DESC, id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, libErr("store: 无法读取播放历史", err)
	}
	defer rows.Close()

	out := make([]PlayRecord, 0, limit)
	for rows.Next() {
		var (
			rec PlayRecord
			at  int64
		)
		if err := rows.Scan(&rec.ID, &rec.SongID, &at, &rec.Source); err != nil {
			return nil, libErr("store: 无法读取播放历史", err)
		}
		rec.PlayedAt = time.Unix(at, 0)
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, libErr("store: 无法读取播放历史", err)
	}
	return out, nil
}

// ClearPlayHistory 清空全部播放历史。历史是辅助数据，清空后不影响歌曲缓存。
func (l *Library) ClearPlayHistory() error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if _, err := l.db.Exec(`DELETE FROM play_history`); err != nil {
		return libErr("store: 无法清空播放历史", err)
	}
	return nil
}

// SongsByIDs 按 ID 批量读取歌曲元数据，返回以 ID 为键的映射。
// 不存在的 ID 不出现在结果里（调用方按「元数据缺失」处理），空输入返回空映射。
// 播放历史只存 song_id，界面要显示歌名/歌手/封面时靠这里回查缓存表。
func (l *Library) SongsByIDs(ids []string) (map[string]domain.SongSummary, error) {
	if l == nil || l.db == nil {
		return nil, errNilStore
	}
	out := make(map[string]domain.SongSummary, len(ids))

	// 去重并跳过空 ID：IN 查询无需重复键，空 ID 也不会命中任何行。
	uniq := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return out, nil
	}

	// SQLite 的 SQL 变量个数有上限（旧版 999）；分块查询，每块 400 个。
	const chunk = 400
	for start := 0; start < len(uniq); start += chunk {
		end := start + chunk
		if end > len(uniq) {
			end = len(uniq)
		}
		part := uniq[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		args := make([]any, len(part))
		for i, id := range part {
			args[i] = id
		}
		rows, err := l.db.Query(
			`SELECT id, hash, title, artists, album_id, album_title,
			        duration_ms, cover_url
			   FROM songs WHERE id IN (`+placeholders+`)`,
			args...,
		)
		if err != nil {
			return nil, libErr("store: 无法读取歌曲缓存", err)
		}
		songs, err := scanSongs(rows)
		rows.Close()
		if err != nil {
			return nil, err
		}
		for _, s := range songs {
			out[s.ID] = s
		}
	}
	return out, nil
}

// nowUnix 是资料库内部的时间源；测试可在同包内替换。
func (l *Library) nowUnix() int64 { return time.Now().Unix() }

// writeTx 跑一个写事务，把内部错误原样返回、其余错误统一包装。
func (l *Library) writeTx(fn func(*sql.Tx) error, msg string) error {
	tx, err := l.db.Begin()
	if err != nil {
		return libErr(msg, err)
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return libErr(msg, err)
	}
	return nil
}

// ---- 内部辅助 ----

func upsertSong(tx *sql.Tx, s domain.SongSummary, at int64) error {
	artists, err := json.Marshal(s.Artists)
	if err != nil {
		return libErr("store: 无法编码歌曲艺术家", err)
	}
	var albumTitle any
	if s.AlbumTitle != nil {
		albumTitle = *s.AlbumTitle
	}
	var duration any
	if s.DurationMS != nil {
		duration = int64(*s.DurationMS)
	}
	if _, err := tx.Exec(
		`INSERT INTO songs(id, hash, title, artists, album_id, album_title,
		                   duration_ms, cover_url, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   hash=excluded.hash, title=excluded.title, artists=excluded.artists,
		   album_id=excluded.album_id, album_title=excluded.album_title,
		   duration_ms=excluded.duration_ms, cover_url=excluded.cover_url,
		   updated_at=excluded.updated_at`,
		s.ID, s.Hash, s.Title, string(artists), s.AlbumID, albumTitle,
		duration, s.CoverURL, at,
	); err != nil {
		return libErr("store: 无法写入歌曲缓存", err)
	}
	return nil
}

func scanSongs(rows *sql.Rows) ([]domain.SongSummary, error) {
	out := make([]domain.SongSummary, 0, 32)
	for rows.Next() {
		var (
			s          domain.SongSummary
			artistsRaw string
			albumTitle sql.NullString
			duration   sql.NullInt64
		)
		if err := rows.Scan(&s.ID, &s.Hash, &s.Title, &artistsRaw, &s.AlbumID,
			&albumTitle, &duration, &s.CoverURL); err != nil {
			return nil, libErr("store: 无法读取歌曲缓存", err)
		}
		if artistsRaw != "" {
			if err := json.Unmarshal([]byte(artistsRaw), &s.Artists); err != nil {
				// 单行坏 JSON 视为无艺术家，不让整页缓存失效。
				s.Artists = nil
			}
		}
		if albumTitle.Valid {
			t := albumTitle.String
			s.AlbumTitle = &t
		}
		// 负时长来自坏缓存；按缺失处理，避免 uint64 回绕成天文数字。
		if duration.Valid && duration.Int64 >= 0 {
			d := uint64(duration.Int64)
			s.DurationMS = &d
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, libErr("store: 无法读取歌曲缓存", err)
	}
	return out, nil
}
