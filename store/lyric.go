package store

// 单曲歌词偏移持久化：按 song_id 存 offset_ms（毫秒）。放进 SQLite 主资料库
// （而不是偏好 JSON），因为它是「每首歌一份」的稀疏数据，按 song_id 查询最
// 自然，也不会把偏好文件撑大。偏移用于手动校正歌词整体快慢；0 表示不偏移。

import "database/sql"

// 偏移边界 ±1 小时：超出即视为误输入，收敛到边界而不是写坏数据。
const (
	lyricOffsetMinMS int64 = -60 * 60 * 1000
	lyricOffsetMaxMS int64 = 60 * 60 * 1000
)

// clampLyricOffset 把偏移收敛到 ±1 小时。
func clampLyricOffset(ms int64) int64 {
	if ms < lyricOffsetMinMS {
		return lyricOffsetMinMS
	}
	if ms > lyricOffsetMaxMS {
		return lyricOffsetMaxMS
	}
	return ms
}

// SetLyricOffset 保存单曲歌词偏移（毫秒）；越界收敛到 ±1h，0 表示不偏移。
func (l *Library) SetLyricOffset(songID string, offsetMS int64) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if songID == "" {
		return libErr("store: 歌曲 ID 无效", nil)
	}
	offsetMS = clampLyricOffset(offsetMS)
	if _, err := l.db.Exec(
		`INSERT INTO lyric_offsets(song_id, offset_ms, updated_at) VALUES(?, ?, ?)
		 ON CONFLICT(song_id) DO UPDATE SET
		   offset_ms=excluded.offset_ms, updated_at=excluded.updated_at`,
		songID, offsetMS, l.nowUnix(),
	); err != nil {
		return libErr("store: 无法保存歌词偏移", err)
	}
	return nil
}

// LyricOffset 读取单曲歌词偏移；没有记录时 ok=false。返回前再收敛一次，
// 防止历史坏数据越界。
func (l *Library) LyricOffset(songID string) (offsetMS int64, ok bool, err error) {
	if l == nil || l.db == nil {
		return 0, false, errNilStore
	}
	if songID == "" {
		return 0, false, nil
	}
	var ms int64
	scanErr := l.db.QueryRow(
		`SELECT offset_ms FROM lyric_offsets WHERE song_id = ?`, songID,
	).Scan(&ms)
	if scanErr == sql.ErrNoRows {
		return 0, false, nil
	}
	if scanErr != nil {
		return 0, false, libErr("store: 无法读取歌词偏移", scanErr)
	}
	return clampLyricOffset(ms), true, nil
}

// ClearLyricOffset 清除单曲歌词偏移；没有记录也返回 nil（幂等）。
func (l *Library) ClearLyricOffset(songID string) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if songID == "" {
		return nil
	}
	if _, err := l.db.Exec(`DELETE FROM lyric_offsets WHERE song_id = ?`, songID); err != nil {
		return libErr("store: 无法清除歌词偏移", err)
	}
	return nil
}
