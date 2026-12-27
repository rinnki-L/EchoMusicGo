package images_audio

// 输出 DTO：对齐 module/images_audio.rs:106-137 的 ArtistImages / Portrait。
// images 是 BTreeMap → JSON 序列化按 key 排序（Go map 的 encoding/json 同此），
// 类别键顺序因此保持一致；每个类别下的图片保持服务端返回顺序。

// Portrait 对齐 images_audio.rs:125-137。
type Portrait struct {
	ID          *string `json:"id"`
	FileHash    *string `json:"file_hash"`
	URL         *string `json:"url"`
	Filename    *string `json:"filename"`
	PublishTime *string `json:"publish_time"`
	Source      *int64  `json:"source"`
}

// ArtistImages 对齐 images_audio.rs:106-124。
type ArtistImages struct {
	ArtistID         *string               `json:"artist_id"`
	Name             *string               `json:"name"`
	PublishStatus    *int64                `json:"publish_status"`
	ResourceHash     *string               `json:"resource_hash"`
	Avatar           *string               `json:"avatar"`
	AvatarURL        *string               `json:"avatar_url"`
	AudioPublishDate *string               `json:"audio_publish_date"`
	Images           map[string][]Portrait `json:"images"`
}
