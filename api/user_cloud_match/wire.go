package user_cloud_match

import "encoding/json"

// wire 是 DefaultDataEnvelope<Value>。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireMatch 对齐 user_cloud_match.rs:18-32（extensions 是 flatten 剩余键）。
type wireMatch struct {
	AlbumAudioID *uint64    `json:"album_audio_id"`
	AudioID      *uint64    `json:"audio_id"`
	AuthorName   string     `json:"author_name"`
	Songname     string     `json:"songname"`
	AudioInfo    *wireAudio `json:"audio_info"`
}

// wireAudio 对齐 user_cloud_match.rs:33-39。
type wireAudio struct {
	Hash string `json:"hash"`
}

var (
	matchConsumedKeys = []string{"album_audio_id", "audio_id", "author_name", "songname", "audio_info"}
	audioConsumedKeys = []string{"hash"}
)
