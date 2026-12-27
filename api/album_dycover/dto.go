package album_dycover

// DynamicCover 对齐 album_dycover.rs:41-45：专辑 id 与可播放的视频 URL 列表。
type DynamicCover struct {
	AlbumID string   `json:"album_id"`
	URLs    []string `json:"urls"`
}
