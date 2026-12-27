package everyday_history

import "encoding/json"

// wire / wireDay / wireList 逐字段照抄上游 module/everyday_history.rs 的响应结构。
// Day 三个字段在上游都走 response::text（数字也容错成文本），这里保留原始字节
// 由 convert 的 text() 统一走 jsonutil.Text，避免类型漂移连坐整行。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireData struct {
	Lists []json.RawMessage `json:"lists"`
}

type wireDay struct {
	Date         json.RawMessage `json:"date"`
	HistoryName  json.RawMessage `json:"history_name"`
	HistoryTitle json.RawMessage `json:"history_title"`
}

type wireList struct {
	SongList []json.RawMessage `json:"song_list"`
}
