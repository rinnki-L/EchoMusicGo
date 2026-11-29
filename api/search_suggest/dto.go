package search_suggest

import "encoding/json"

// Suggestions 对齐 search_suggest.rs:85-91（端点独有 DTO）。
type Suggestions struct {
	Groups                 []SuggestionGroup  `json:"groups"`
	SingerShortcutExtension json.RawMessage    `json:"singer_shortcut_extension,omitempty"`
	ShortcutsExtension      json.RawMessage    `json:"shortcuts_extension,omitempty"`
}

type SuggestionGroup struct {
	Title         string       `json:"title"`
	ReportedCount *uint64      `json:"reported_count,omitempty"`
	Items         []Suggestion `json:"items"`
}

type Suggestion struct {
	Text     string   `json:"text"`
	Matches  *uint64  `json:"matches,omitempty"`
	Heat     *uint64  `json:"heat,omitempty"`
	Source   string   `json:"source"`
	Subtitle string   `json:"subtitle"`
	Tags     []string `json:"tags,omitempty"`
	Jump     *Jump    `json:"jump,omitempty"`
}

type Jump struct {
	Kind string  `json:"type"`
	ID   *uint64 `json:"id,omitempty"`
	URL  string  `json:"url"`
}
