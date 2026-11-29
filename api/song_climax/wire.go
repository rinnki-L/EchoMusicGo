// Package song_climax 对应上游 module/song_climax.rs（歌曲高潮片段）。
package song_climax

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      []wireItem      `json:"data"`
}

type wireItem struct {
	StartTime json.RawMessage `json:"start_time"`
	EndTime   json.RawMessage `json:"end_time"`
	Hash      *string         `json:"hash"`
}
