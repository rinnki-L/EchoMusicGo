// Package video_url 对应上游 crates/echo-api/src/module/video_url.rs：
// MV 取址（trackermv 网关）。按 hash 取合作方的直链、备份链与权限快照。
package video_url

import (
	"encoding/json"
)

// wireURL 对齐 video_url.rs:19-27（Deserialize + Serialize）。
// downurl/backupdownurl/filesize + #[serde(flatten)] extension。
type wireURL struct {
	DownURL       string                     `json:"downurl"`
	BackupDownURL any                        `json:"backupdownurl"`
	Filesize      *uint64                    `json:"filesize"`
	Extension     map[string]json.RawMessage `json:"-"`
}

// VideoURL 对齐 video_url.rs:29-35 的输出 DTO。
type VideoURL struct {
	URL        string                     `json:"url"`
	BackupURLs []string                   `json:"backup_urls"`
	SizeBytes  *uint64                    `json:"size_bytes"`
	Privilege  json.RawMessage            `json:"privilege"`
	Extension  map[string]json.RawMessage `json:"extension"`
}
