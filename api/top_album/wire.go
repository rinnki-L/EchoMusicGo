// Package top_album 对应上游 module/top_album.rs（新专辑推荐）。
package top_album

import "encoding/json"

// wire 对齐 top_album.rs:9 的 Envelope<Value>。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireData 对齐 top_album.rs:10-22。
type wireData struct {
	Chn       []wireAlbum `json:"chn"`
	Eur       []wireAlbum `json:"eur"`
	Jpn       []wireAlbum `json:"jpn"`
	Kor       []wireAlbum `json:"kor"`
	Timestamp *uint64     `json:"timestamp"`
}

// wireAlbum 对齐 top_album.rs:23-50。
type wireAlbum struct {
	AlbumID     *uint64  `json:"albumid"`
	AlbumName   string   `json:"albumname"`
	SingerID    *uint64  `json:"singerid"`
	SingerName  string   `json:"singername"`
	Intro       string   `json:"intro"`
	PublishTime string   `json:"publishtime"`
	ImgURL      string   `json:"imgurl"`
	IsFirst     *uint32  `json:"isfirst"`
	SongCount   *uint64  `json:"songcount"`
	Privilege   *uint32  `json:"privilege"`
	TransParam  wireTags `json:"trans_param"`
	Quality     *uint32  `json:"quality"`
	AdID        *uint64  `json:"ad_id"`
}

// wireTags 对齐 top_album.rs:51-55。
type wireTags struct {
	SpecialTag string `json:"special_tag"`
}
