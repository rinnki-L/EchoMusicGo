package everyday_more

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireData struct {
	SongList     []json.RawMessage `json:"song_list"`
	SongListSize *uint64           `json:"song_list_size"`
}
