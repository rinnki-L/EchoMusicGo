// Package album_detail 对应上游 module/album_detail.rs（专辑详情）。
package album_detail

import "encoding/json"

type wire struct {
	Status    uint32            `json:"status"`
	ErrorCode int64             `json:"error_code"`
	Data      []json.RawMessage `json:"data"`
}

type wireAlbum struct {
	AlbumID        string       `json:"album_id"`
	AlbumName      string       `json:"album_name"`
	Authors        []wireAuthor `json:"authors"`
	SizableCover   string       `json:"sizable_cover"`
	PublishDate    string       `json:"publish_date"`
	PublishCompany string       `json:"publish_company"`
	Intro          string       `json:"intro"`
	Language       string       `json:"language"`
	Type           string       `json:"type"`
	Heat           string       `json:"heat"`
	Quality        string       `json:"quality"`
	Exclusive      string       `json:"exclusive"`
	IsPublish      string       `json:"is_publish"`
}

type wireAuthor struct {
	AuthorID   string `json:"author_id"`
	AuthorName string `json:"author_name"`
}
