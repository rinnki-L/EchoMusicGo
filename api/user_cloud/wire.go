// wire 字段照抄 user_cloud.rs:74-158 的 Data/Row/Author/AlbumInfo。
// 指针字段对应上游 response::optional，字符串字段对应 response::text，
// 列表对应 response::list，对象对应 response::object（宽容）；容错交给 jsonutil。
package user_cloud

import "encoding/json"

// wire 是云盘列表响应信封（DefaultDataEnvelope<Value>）。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireRow 对齐 user_cloud.rs:82-126（extension 是 flatten 剩余键，单独从原始 map 捕获）。
type wireRow struct {
	KVid            *uint64        `json:"kv_id"`
	AlbumAudioID    *uint64        `json:"album_audio_id"`
	KmrAlbumAudioID *uint64        `json:"kmr_album_audio_id"`
	AudioID         *uint64        `json:"audio_id"`
	Hash            string         `json:"hash"`
	HashStd         string         `json:"hash_std"`
	Name            string         `json:"name"`
	Size            *uint64        `json:"size"`
	TimeLen         *uint64        `json:"timelen"`
	Bitrate         *uint64        `json:"bitrate"`
	AddTime         *uint64        `json:"add_time"`
	SortOrder       *int64         `json:"sort_order"`
	Ext             string         `json:"ext"`
	MvType          *uint32        `json:"mvtype"`
	MvID            string         `json:"mvid"`
	MvHash          string         `json:"mvhash"`
	MvTrack         string         `json:"mvtrack"`
	AuthorName      string         `json:"author_name"`
	Authors         []wireAuthor   `json:"authors"`
	AlbumInfo       *wireAlbumInfo `json:"album_info"`
}

// wireAuthor 对齐 user_cloud.rs:128-140。
type wireAuthor struct {
	AuthorID      *uint64 `json:"author_id"`
	AuthorName    string  `json:"author_name"`
	IsPublish     *uint32 `json:"is_publish"`
	SizableAvatar string  `json:"sizable_avatar"`
}

// wireAlbumInfo 对齐 user_cloud.rs:142-158。
type wireAlbumInfo struct {
	AlbumID      *uint64 `json:"album_id"`
	AlbumName    string  `json:"album_name"`
	Category     *uint32 `json:"category"`
	IsPublish    *uint32 `json:"is_publish"`
	PublishDate  string  `json:"publish_date"`
	SizableCover string  `json:"sizable_cover"`
}

// rowConsumedKeys / albumConsumedKeys / authorConsumedKeys 是各层已命名字段的
// wire 键；extension_of（user_cloud.rs:160-184）从原始 map 中剔除这些键后，
// 把剩余键作为 provider 扩展返回（浅层、逐层）。
var (
	rowConsumedKeys = []string{
		"kv_id", "album_audio_id", "kmr_album_audio_id", "audio_id", "hash", "hash_std",
		"name", "size", "timelen", "bitrate", "add_time", "sort_order", "ext",
		"mvtype", "mvid", "mvhash", "mvtrack", "author_name", "authors", "album_info",
	}
	albumConsumedKeys = []string{
		"album_id", "album_name", "category", "is_publish", "publish_date", "sizable_cover",
	}
	authorConsumedKeys = []string{
		"author_id", "author_name", "is_publish", "sizable_avatar",
	}
)
