package privilege_lite

import (
	"encoding/json"

	"probe/domain"
)

// wire 对齐 module/privilege_lite.rs:8-18：status/error_code 严格标量，data 为
// 资源数组。每条资源用 IR 单独解析（variant 是 #[serde(flatten)]，与资源顶层
// 字段同层，不能靠嵌入结构体——jsonutil 会跳过未导出匿名字段）。
type wire struct {
	Status    uint32            `json:"status"`
	ErrorCode int64             `json:"error_code"`
	Data      []json.RawMessage `json:"data"`
}

// resource 对齐 privilege_lite.rs:19-42 的非扁平字段；variant 字段另行从同一
// 对象上解码。
type resource struct {
	ID           *uint64         `json:"id"`
	AlbumID      string          `json:"album_id"`
	AlbumAudioID *uint64         `json:"album_audio_id"`
	Name         string          `json:"name"`
	Singername   string          `json:"singername"`
	Albumname    *string         `json:"albumname"`
	TransParam   json.RawMessage `json:"trans_param"`
	RelateGoods  []variant       `json:"relate_goods"`
	Error        *int64          `json:"_errno"`
	Message      string          `json:"_msg"`
}

// variant 对齐 privilege_lite.rs:43-72。
type variant struct {
	Message     string  `json:"_msg"`
	ErrorCode   *int64  `json:"_errno"`
	Hash        string  `json:"hash"`
	Quality     string  `json:"quality"`
	Level       *uint32 `json:"level"`
	Privilege   *uint32 `json:"privilege"`
	Status      *uint32 `json:"status"`
	FailProcess *uint32 `json:"fail_process"`
	PayType     *uint32 `json:"pay_type"`
	Price       *uint32 `json:"price"`
	// Info 对齐 `#[serde(default, deserialize_with = "response::object")]`：
	// 先保留原始 JSON，再由 convert 侧按 optional object 解码，任何失败都退化
	// 为 Info::default()，不能把 info:""/info:123 升级成整条响应 decode 失败。
	Info json.RawMessage `json:"info"`
}

// info 对齐 privilege_lite.rs:73-87。
type info struct {
	Duration *uint64 `json:"duration"`
	Filesize *uint64 `json:"filesize"`
	Bitrate  *uint64 `json:"bitrate"`
	Extname  string  `json:"extname"`
	Image    string  `json:"image"`
}

// trans 对齐 privilege_lite.rs:88-105 已建模的键；其余键进 presentation_extension。
type trans struct {
	Language       string               `json:"language"`
	OGG128Hash     *string              `json:"ogg_128_hash"`
	OGG128Filesize *uint64              `json:"ogg_128_filesize"`
	OGG320Hash     *string              `json:"ogg_320_hash"`
	OGG320Filesize *uint64              `json:"ogg_320_filesize"`
	HashOffset     *domain.PreviewRange `json:"hash_offset"`
	Qualitymap     *domain.QualityMap   `json:"qualitymap"`
}
