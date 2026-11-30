// Package everyday_recommend 对应上游 module/everyday_recommend.rs（每日推荐）。
package everyday_recommend

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireData struct {
	SongList     []json.RawMessage `json:"song_list"`
	CreationDate string            `json:"creation_date"`
	SubTitle     string            `json:"sub_title"`
}
