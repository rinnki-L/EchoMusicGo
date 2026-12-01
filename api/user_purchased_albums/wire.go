package user_purchased_albums

// wire 字段照抄上游 user_purchased_albums.rs:17-38。
type wireData struct {
	Total *uint64   `json:"total"`
	Goods []wireRow `json:"goods"`
}

type wireRow struct {
	AlbumID    *uint64 `json:"album_id"`
	AlbumName  string  `json:"album_name"`
	SingerName string  `json:"singer_name"`
	Cover      string  `json:"cover"`
	IsPublish  *uint32 `json:"is_publish"`
}

var rowKnownKeys = []string{"album_id", "album_name", "singer_name", "cover", "is_publish"}
