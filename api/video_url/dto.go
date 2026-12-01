package video_url

import "encoding/json"

// VideoUrl 对齐 video_url.rs:33-41。privilege/extension 保留原始 JSON。
type VideoUrl struct {
	URL        string          `json:"url"`
	BackupURLs []string        `json:"backup_urls"`
	SizeBytes  *uint64         `json:"size_bytes"`
	Privilege  json.RawMessage `json:"privilege,omitempty"`
	Extension  map[string]any  `json:"extension"`
}
