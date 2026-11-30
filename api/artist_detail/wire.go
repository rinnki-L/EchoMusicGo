// Package artist_detail 对应上游 module/artist_detail.rs（歌手详情）。
package artist_detail

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireArtist struct {
	AuthorID      string      `json:"author_id"`
	AuthorName    string      `json:"author_name"`
	SizableAvatar string      `json:"sizable_avatar"`
	Birthday      string      `json:"birthday"`
	Fansnums      *uint64     `json:"fansnums"`
	AlbumCount    *uint64     `json:"album_count"`
	MVCount       *uint64     `json:"mv_count"`
	IsPublish     *uint32     `json:"is_publish"`
	LongIntro     []wireIntro `json:"long_intro"`
}

type wireIntro struct {
	Content string `json:"content"`
}
