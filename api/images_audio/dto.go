package images_audio

// ArtistImages 对齐 images_audio.rs:84-95。Images 是服务端的分类 key →
// 图片列表；{size} 模板原样保留（上游注释 :91）。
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

// Portrait 对齐 images_audio.rs:96-104。
type Portrait struct {
	ID          *string `json:"id"`
	FileHash    *string `json:"file_hash"`
	URL         *string `json:"url"`
	Filename    *string `json:"filename"`
	PublishTime *string `json:"publish_time"`
	Source      *int64  `json:"source"`
}
