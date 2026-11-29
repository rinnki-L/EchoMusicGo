// Package login_qr_check 对应上游 crates/echo-api/src/module/login_qr_check.rs。
package login_qr_check

import "encoding/json"

// wireState 对齐 module/login_qr_check.rs:14-18（WireState.status）。
type wireState struct {
	Status json.Number `json:"status"`
}

// wireAuthorization 对齐 module/login_qr_check.rs:19-29（WireAuthorization）。
// userid/token 走 scalar，nickname/pic 走 text。
type wireAuthorization struct {
	UserID   json.Number `json:"userid"`
	Token    string      `json:"token"`
	Nickname string      `json:"nickname"`
	Pic      string      `json:"pic"`
}
