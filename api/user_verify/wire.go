// Package user_verify 对应上游 crates/echo-api/src/module/user_verify.rs，
// 实现播放授权端点。wire 字段照抄上游响应，容错交给 jsonutil。
package user_verify

// 信封用 jsonutil.Envelope[any]（对齐 user_verify.rs:8 Wire）。

// wireData 对齐 user_verify.rs:9-15。auth 是原始 JSON 值，必须是非空字符串
// （成功路径）；valid 是 u32 可选标志。
type wireData struct {
	Valid *uint32 `json:"valid"`
	Auth  any     `json:"auth"`
}
