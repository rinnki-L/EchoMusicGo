// Package login_cellphone 对应上游 crates/echo-api/src/module/login_cellphone.rs。
package login_cellphone

// wireCandidate 对齐 module/login_cellphone.rs:107-123（WireCandidate）。
type wireCandidate struct {
	UserID   uint64  `json:"userid"`
	Nickname string  `json:"nickname"`
	Username string  `json:"username"`
	Pic      string  `json:"pic"`
	AppID    *uint64 `json:"appid"`
}
