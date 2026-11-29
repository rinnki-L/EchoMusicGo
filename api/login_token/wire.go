// Package login_token 对应上游 crates/echo-api/src/module/login_token.rs。
package login_token

// wireCredentials 对齐 module/login_token.rs:27-31（WireCredentials）。
type wireCredentials struct {
	Token string `json:"token"`
}
