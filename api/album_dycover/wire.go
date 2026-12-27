package album_dycover

import "encoding/json"

// wire 对齐 album_dycover.rs:10-31。status/error_code 由容错解码读取数值，
// data 是对象数组。
type wire struct {
	Status    uint32            `json:"status"`
	ErrorCode int64             `json:"error_code"`
	Data      []json.RawMessage `json:"data"`
}

type wireItem struct {
	Base    *wireBase  `json:"base"`
	Dycover *wireVideo `json:"dycover"`
}

type wireBase struct {
	AlbumID *uint64 `json:"album_id"`
}

type wireVideo struct {
	H264URL       *string  `json:"h264_url"`
	H264BackupURL []string `json:"h264_backup_url"`
}
