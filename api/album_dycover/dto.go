package album_dycover

// DynamicCover 对齐 album_dycover.rs:42-46。album_id 是文本（回退后格式化）。
type DynamicCover struct {
	AlbumID string   `json:"album_id"`
	URLs    []string `json:"urls"`
}
