package search_lyric

// Candidate 对齐 search_lyric.rs:98-106（端点独有 DTO）。
type Candidate struct {
	SourceID         string  `json:"source_id"`
	AccessKey        string  `json:"access_key"`
	Artist           string  `json:"artist"`
	Nickname         string  `json:"nickname"`
	Title            string  `json:"title"`
	DurationMS       *uint64 `json:"duration_ms,omitempty"`
	SourceLabel      string  `json:"source_label"`
	Language         string  `json:"language"`
	WordTimed        *bool   `json:"word_timed,omitempty"`
	Score            *uint32 `json:"score,omitempty"`
	Scrollable       *bool   `json:"scrollable,omitempty"`
	SourceFormatCode *uint32 `json:"source_format_code,omitempty"`
	ContentTypeCode  *uint32 `json:"content_type_code,omitempty"`
}
