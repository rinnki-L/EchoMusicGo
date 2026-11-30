// Package krm_audio 对应上游 module/krm_audio.rs（歌曲资料展示）。
package krm_audio

import "encoding/json"

// wire 对齐 krm_audio.rs:11-21。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireRecord 对齐 krm_audio.rs:22-32。
type wireRecord struct {
	Base      wireBase     `json:"base"`
	AlbumInfo *wireAlbum   `json:"album_info"`
	Authors   []wireAuthor `json:"authors"`
	Extra     *wireExtra   `json:"extra"`
}

// wireBase 对齐 krm_audio.rs:33-47。
type wireBase struct {
	AlbumAudioID string  `json:"album_audio_id"`
	AlbumID      string  `json:"album_id"`
	Songname     string  `json:"songname"`
	AlbumName    string  `json:"album_name"`
	Language     *string `json:"language"`
	PublishDate  *string `json:"publish_date"`
}

// wireAlbum 对齐 krm_audio.rs:48-56。
type wireAlbum struct {
	AlbumName   string  `json:"album_name"`
	Cover       string  `json:"cover"`
	PublishDate *string `json:"publish_date"`
}

// wireExtra 对齐 krm_audio.rs:57-69。
type wireExtra struct {
	Composer *string  `json:"composer"`
	Lyrics   *string  `json:"lyrics"`
	BPM      *float64 `json:"bpm"`
	BPMType  *string  `json:"bpm_type"`
	BPMDesc  *string  `json:"bpm_desc"`
}

// wireAuthor 对齐 krm_audio.rs:84-88。
type wireAuthor struct {
	Base wireAuthorBase `json:"base"`
}

// wireAuthorBase 对齐 krm_audio.rs:89-99。
type wireAuthorBase struct {
	AuthorID   *uint64 `json:"author_id"`
	AuthorName string  `json:"author_name"`
	Avatar     string  `json:"avatar"`
	IsPublish  *uint32 `json:"is_publish"`
}
