// wire 字段照抄 user_cloud_url.rs:22-53。Data.extra 是 flatten 剩余键，
// 从原始 map 捕获（见 convert）。
package user_cloud_url

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireData struct {
	URL       string  `json:"url"`
	BackupURL any     `json:"backup_url"`
	Size      *uint64 `json:"fileSize"`
	Extension string  `json:"extName"`
	Hash      string  `json:"hash"`
}

// consumedKeys 是 Data 已命名字段的 wire 键；剩余键作为 provider_extension。
var consumedKeys = []string{"url", "backup_url", "fileSize", "extName", "hash"}
