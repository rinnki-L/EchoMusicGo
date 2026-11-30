// Package artist_albums 对应上游 module/artist_albums.rs（歌手专辑）。
package artist_albums

import "encoding/json"

// wire 对齐 artist_albums.rs:10-20（total/data 在信封顶层）。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Total     *uint64         `json:"total"`
	Data      json.RawMessage `json:"data"`
}

// wireAuthor 对齐 artist_albums.rs:21-27。
type wireAuthor struct {
	AuthorID   *uint64 `json:"author_id"`
	AuthorName string  `json:"author_name"`
}

// wireAlbum 对齐 artist_albums.rs:28-42。
type wireAlbum struct {
	AlbumID      *uint64      `json:"album_id"`
	AlbumName    string       `json:"album_name"`
	AuthorName   string       `json:"author_name"`
	Authors      []wireAuthor `json:"authors"`
	SizableCover string       `json:"sizable_cover"`
	PublishDate  string       `json:"publish_date"`
}
