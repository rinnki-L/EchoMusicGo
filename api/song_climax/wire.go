package song_climax

import "encoding/json"

// wire 对齐 module/song_climax.rs:13-31：status/error_code 严格标量；data 是
// Option<Vec<Item>>，缺失/null 或任何无法解码为列表的形态都退化为空（可选语义）。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// wireItem 对齐 song_climax.rs:22-31：start_time/end_time 是「毫秒」自定义类型
// （字符串按十进制解析，数字走精确无符号），解码失败按 optional 落 nil。
type wireItem struct {
	StartTime json.RawMessage `json:"start_time"`
	EndTime   json.RawMessage `json:"end_time"`
	Hash      *string         `json:"hash"`
}
