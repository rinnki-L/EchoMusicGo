package user_cloud_upload

import "encoding/json"

// wire 是 DefaultDataEnvelope<Value>（status/error_code 必填，data 宽容）。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireAddedFile 只解 AddedFile 的命名字段；metadata 是剩余键。
type wireAddedFile struct {
	KVid         *uint64 `json:"kv_id"`
	AlbumAudioID *uint64 `json:"album_audio_id"`
	Hash         string  `json:"hash"`
}

// addedFileConsumedKeys 是 AddedFile 已命名字段键，其余进 metadata。
var addedFileConsumedKeys = []string{"kv_id", "album_audio_id", "hash"}
