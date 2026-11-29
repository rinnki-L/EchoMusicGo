// Package login 对应上游 crates/echo-api/src/module/login.rs（密码登录）。
package login

// wireEnvelope 对齐 module/login.rs:21-36：
// 成功信封 status/error_code/data；失败文案可能来自 data/error/message/msg。
type wireEnvelope struct {
	Status    uint32 `json:"status"`
	ErrorCode int64  `json:"error_code"`
	Data      any    `json:"data"`
	Error     any    `json:"error"`
	Message   any    `json:"message"`
	Msg       any    `json:"msg"`
}
