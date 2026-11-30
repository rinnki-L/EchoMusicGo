// Package privilege_lite 对应上游 module/privilege_lite.rs（歌曲权益）。
package privilege_lite

import (
	"encoding/json"

	"probe/domain"
)

// wire 对齐 privilege_lite.rs:13-21。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireResource 对齐 privilege_lite.rs:22-48（Variant 以同名字段内联）。
type wireResource struct {
	ID           *uint64       `json:"id"`
	AlbumID      string        `json:"album_id"`
	AlbumAudioID *uint64       `json:"album_audio_id"`
	Name         string        `json:"name"`
	SingerName   string        `json:"singername"`
	AlbumName    *string       `json:"albumname"`
	Message      string        `json:"_msg"`
	ErrorCode    *int64        `json:"_errno"`
	Hash         string        `json:"hash"`
	Quality      string        `json:"quality"`
	Level        *uint32       `json:"level"`
	Privilege    *uint32       `json:"privilege"`
	Status       *uint32       `json:"status"`
	FailProcess  *uint32       `json:"fail_process"`
	PayType      *uint32       `json:"pay_type"`
	Price        *uint32       `json:"price"`
	Info         wireInfo      `json:"info"`
	TransParam   any           `json:"trans_param"`
	RelateGoods  []wireVariant `json:"relate_goods"`
}

// wireVariant 对齐 privilege_lite.rs:49-81。
type wireVariant struct {
	Message     string   `json:"_msg"`
	ErrorCode   *int64   `json:"_errno"`
	Hash        string   `json:"hash"`
	Quality     string   `json:"quality"`
	Level       *uint32  `json:"level"`
	Privilege   *uint32  `json:"privilege"`
	Status      *uint32  `json:"status"`
	FailProcess *uint32  `json:"fail_process"`
	PayType     *uint32  `json:"pay_type"`
	Price       *uint32  `json:"price"`
	Info        wireInfo `json:"info"`
}

// wireInfo 对齐 privilege_lite.rs:82-94。
type wireInfo struct {
	Duration *uint64 `json:"duration"`
	Filesize *uint64 `json:"filesize"`
	Bitrate  *uint64 `json:"bitrate"`
	Extname  string  `json:"extname"`
	Image    string  `json:"image"`
}

// wireTrans 对齐 privilege_lite.rs:95-113 的已映射字段。
type wireTrans struct {
	Language   string               `json:"language"`
	Ogg128Hash *string              `json:"ogg_128_hash"`
	Ogg128Size *uint64              `json:"ogg_128_filesize"`
	Ogg320Hash *string              `json:"ogg_320_hash"`
	Ogg320Size *uint64              `json:"ogg_320_filesize"`
	Preview    *domain.PreviewRange `json:"hash_offset"`
	QualityMap *domain.QualityMap   `json:"qualitymap"`
}

// transKnownKeys 是该模块显式映射的 trans_param 键；其余进入 presentation_extension。
var transKnownKeys = []string{
	"language", "ogg_128_hash", "ogg_128_filesize", "ogg_320_hash", "ogg_320_filesize",
	"hash_offset", "qualitymap",
}
