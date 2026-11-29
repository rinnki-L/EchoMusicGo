package lyric

// wire 对齐 lyric.rs:14-24 的 Wire：status/error_code/contenttype 走严格标量
// （response.rs scalar），content 走宽容文本（response.rs text）。
// 字段照抄上游名，不按 Go 直觉改名；解码统一交给 jsonutil。
type wire struct {
	Status      uint32 `json:"status"`
	ErrorCode   int64  `json:"error_code"`
	ContentType uint32 `json:"contenttype"`
	Content     string `json:"content"`
}
