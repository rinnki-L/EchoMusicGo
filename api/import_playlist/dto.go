package import_playlist

// ImportTask 对齐 import_playlist.rs:140-154 的 ImportTask。
type ImportTask struct {
	TaskID      *uint64 `json:"task_id"`
	UserID      *uint64 `json:"user_id"`
	CloudListID *uint64 `json:"cloud_list_id"`
	Source      *uint32 `json:"source"`
	TaskType    *uint32 `json:"task_type"`
	Status      *int32  `json:"status"`
	Title       string  `json:"title"`
	Total       *uint64 `json:"total"`
	Matched     *uint64 `json:"matched"`
	Imported    *uint64 `json:"imported"`
	Missed      *uint64 `json:"missed"`
	Message     string  `json:"message"`
}

// MissedTrack 对齐 import_playlist.rs:155-161 的 MissedTrack。
type MissedTrack struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Reason string `json:"reason"`
}

// ImportResult 对齐 import_playlist.rs:162-168 的 ImportResult。
type ImportResult struct {
	Task         ImportTask    `json:"task"`
	MissedTracks []MissedTrack `json:"missed_tracks"`
	Page         uint32        `json:"page"`
	PageSize     uint32        `json:"page_size"`
}

// ImportUpload 对齐 import_playlist.rs:254-258 的 convert_upload：
// submit_img 只返回字符串确认，这里固定 {"uploaded":true}。
type ImportUpload struct {
	Uploaded bool `json:"uploaded"`
}

// ImportCount 对齐 import_playlist.rs:259-263 的 convert_count。
type ImportCount struct {
	UserID      *uint64 `json:"user_id"`
	Count       *uint64 `json:"count"`
	FailedCount *uint64 `json:"failed_count"`
}
