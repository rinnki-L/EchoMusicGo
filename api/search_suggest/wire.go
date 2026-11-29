// Package search_suggest 对应上游 crates/echo-api/src/module/search_suggest.rs（搜索建议）。
package search_suggest

import "encoding/json"

// wire 对齐 search_suggest.rs:11-24（扁平信封，data 是 list）。
type wire struct {
	Status          uint32          `json:"status"`
	ErrorCode       int64           `json:"error_code"`
	Data            json.RawMessage `json:"data"`
	SingerShortcut  json.RawMessage `json:"SingerShortcut"`
	Shortcuts       json.RawMessage `json:"Shortcuts"`
}

// wireGroup 对齐 search_suggest.rs:26-33（字段名用上游别名）。
type wireGroup struct {
	Label        string     `json:"LableName"`
	ReportedCount *uint64   `json:"RecordCount"`
	Items        []wireItem `json:"RecordDatas"`
}

type wireItem struct {
	Text     string    `json:"HintInfo"`
	Matches  *uint64   `json:"MatchCount"`
	Heat     *uint64   `json:"Hot"`
	Source   string    `json:"Use"`
	Subtitle string    `json:"subtitle"`
	Tags     []string  `json:"tags"`
	Jump     *wireJump `json:"jump"`
}

type wireJump struct {
	Kind string  `json:"type"`
	ID   *uint64 `json:"id"`
	URL  string  `json:"url"`
}
