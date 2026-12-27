package store

// 单曲歌词来源选择持久化：记住用户为某首歌在「选择歌词」弹层里选中的候选
// （source_id + access_key）。下次加载这首歌时优先用记住的候选，而不是默认的
// 第一条。清空（恢复智能推荐）即删除记录。与 lyric_offsets 同库同表族，
// 都按 song_id 稀疏存放。

import "database/sql"

// SetLyricChoice 记住某首歌选中的歌词候选；source_id 为空视为清除。
func (l *Library) SetLyricChoice(songID, sourceID, accessKey string) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if songID == "" {
		return libErr("store: 歌曲 ID 无效", nil)
	}
	if sourceID == "" {
		return l.ClearLyricChoice(songID)
	}
	if _, err := l.db.Exec(
		`INSERT INTO lyric_choices(song_id, source_id, access_key, updated_at) VALUES(?, ?, ?, ?)
		 ON CONFLICT(song_id) DO UPDATE SET
		   source_id=excluded.source_id, access_key=excluded.access_key,
		   updated_at=excluded.updated_at`,
		songID, sourceID, accessKey, l.nowUnix(),
	); err != nil {
		return libErr("store: 无法保存歌词选择", err)
	}
	return nil
}

// LyricChoice 读取某首歌记住的歌词候选；没有记录时 ok=false。
func (l *Library) LyricChoice(songID string) (sourceID, accessKey string, ok bool, err error) {
	if l == nil || l.db == nil {
		return "", "", false, errNilStore
	}
	if songID == "" {
		return "", "", false, nil
	}
	scanErr := l.db.QueryRow(
		`SELECT source_id, access_key FROM lyric_choices WHERE song_id = ?`, songID,
	).Scan(&sourceID, &accessKey)
	if scanErr == sql.ErrNoRows {
		return "", "", false, nil
	}
	if scanErr != nil {
		return "", "", false, libErr("store: 无法读取歌词选择", scanErr)
	}
	return sourceID, accessKey, sourceID != "", nil
}

// ClearLyricChoice 清除某首歌记住的候选（恢复智能推荐）；幂等。
func (l *Library) ClearLyricChoice(songID string) error {
	if l == nil || l.db == nil {
		return errNilStore
	}
	if songID == "" {
		return nil
	}
	if _, err := l.db.Exec(`DELETE FROM lyric_choices WHERE song_id = ?`, songID); err != nil {
		return libErr("store: 无法清除歌词选择", err)
	}
	return nil
}
