package login_qq

import (
	"probe/api/loginkit"
	"probe/domain"
)

// Convert 是纯函数：对齐 login_qq.rs:55-100 的 convert；与 login_openplat 共用
// loginkit.DecodeLoginResponse（同一个 authorization() 语义）。
func Convert(raw []byte, seed string) (*domain.LoginAuthorization, error) {
	return loginkit.DecodeLoginResponse(raw, seed)
}
