// Package images_audio 对应上游 module/images_audio.rs（歌曲关联的歌手图片）。
//
// wire 字段照抄上游响应（images_audio.rs:41-83）：可选结构体/列表走指针字段
// （response::optional / optional_map），列表元素严格。
package images_audio

import "encoding/json"

// wireArtist 对齐 images_audio.rs:50-68。
type wireArtist struct {
	AuthorID         *string `json:"author_id"`
	AuthorName       *string `json:"author_name"`
	IsPublish        *int64  `json:"is_publish"`
	ResHash          *string `json:"res_hash"`
	Avatar           *string `json:"avatar"`
	SizableAvatar    *string `json:"sizable_avatar"`
	AudioPublishDate *string `json:"audio_publish_date"`
	// imgs 对应 Option<BTreeMap<String, Option<Vec<WirePortrait>>>>：
	// 先保留原始 JSON，再按 optional_map 语义逐条宽容解码（非对象 → 空 map）。
	Imgs json.RawMessage `json:"imgs"`
}

// wirePortrait 对齐 images_audio.rs:69-83。
type wirePortrait struct {
	ID              *string `json:"id"`
	FileHash        *string `json:"file_hash"`
	SizablePortrait *string `json:"sizable_portrait"`
	Filename        *string `json:"filename"`
	PublishTime     *string `json:"publish_time"`
	Source          *int64  `json:"source"`
}
