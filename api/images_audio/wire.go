package images_audio

import "encoding/json"

// wire 对齐 module/images_audio.rs:44-55：status/error_code 严格标量，data 是
// 「按请求资源分组」的歌手数组（Vec<Vec<WireArtist>>）。
type wire struct {
	Status    uint32         `json:"status"`
	ErrorCode int64          `json:"error_code"`
	Data      [][]wireArtist `json:"data"`
}

// wireArtist 对齐 images_audio.rs:56-85。
type wireArtist struct {
	AuthorID         *string `json:"author_id"`
	AuthorName       *string `json:"author_name"`
	IsPublish        *int64  `json:"is_publish"`
	ResHash          *string `json:"res_hash"`
	Avatar           *string `json:"avatar"`
	SizableAvatar    *string `json:"sizable_avatar"`
	AudioPublishDate *string `json:"audio_publish_date"`
	// imgs 是 optional_map<String, Option<Vec<WirePortrait>>>：非对象 → 空；单键坏值 → 空。
	Imgs json.RawMessage `json:"imgs"`
}

// wirePortrait 对齐 images_audio.rs:86-105。
type wirePortrait struct {
	ID              *string `json:"id"`
	FileHash        *string `json:"file_hash"`
	SizablePortrait *string `json:"sizable_portrait"`
	Filename        *string `json:"filename"`
	PublishTime     *string `json:"publish_time"`
	Source          *int64  `json:"source"`
}
