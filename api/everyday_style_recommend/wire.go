// Package everyday_style_recommend 对应上游 module/everyday_style_recommend.rs。
package everyday_style_recommend

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireData struct {
	SongList []json.RawMessage `json:"song_list"`
	TagInfo  []wireGroup       `json:"tag_info"`
}

type wireGroup struct {
	Name  string    `json:"name"`
	Child []wireTag `json:"child"`
}

type wireTag struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Selected *uint32 `json:"default"`
}
