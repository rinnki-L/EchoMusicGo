package user_history

// HistoryPage 对齐 user_history.rs:25-33。
type HistoryPage struct {
	UserID string  `json:"user_id"`
	Cursor *string `json:"cursor"`
	// Finished / HasMore 未知时保持 nil（上游 omitted/unexpressible）。
	Finished *bool         `json:"finished"`
	HasMore  *bool         `json:"has_more"`
	Items    []HistoryItem `json:"items"`
}

// HistoryItem 对齐 user_history.rs:35-51。
type HistoryItem struct {
	SongID     string  `json:"song_id"`
	Name       string  `json:"name"`
	Artist     string  `json:"artist"`
	Album      string  `json:"album"`
	AlbumID    *string `json:"album_id"`
	AudioID    *string `json:"audio_id"`
	Hash       string  `json:"hash"`
	Cover      *string `json:"cover"`
	DurationMS *uint64 `json:"duration_ms"`
	Bitrate    *uint32 `json:"bitrate"`
	PlayCount  *uint64 `json:"play_count"`
	// LastPlayedAt 是上游 ot（秒级 Unix 时间）。
	LastPlayedAt *uint64 `json:"last_played_at"`
}
