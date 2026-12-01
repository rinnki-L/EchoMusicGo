package login_openplat

import (
	"probe/api/loginkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// wireOAuth 对齐 login_openplat.rs:76-84 的 WireOauth：errcode/openid/access_token 全 optional。
type wireOAuth struct {
	ErrCode     *int64  `json:"errcode"`
	OpenID      *string `json:"openid"`
	AccessToken *string `json:"access_token"`
}

// ConvertFinish 对齐 login_openplat.rs:86-100：与 login_qq 相同的凭证解密。
func ConvertFinish(raw []byte, seed string) (*domain.LoginAuthorization, error) {
	return loginkit.DecodeLoginResponse(raw, seed)
}

// ConvertOAuth 对齐 login_openplat.rs:85-99 的 convert_oauth：
// errcode 非 0 → provider 失效；openid/access_token 必须存在且非空。
func ConvertOAuth(raw []byte) (*loginkit.Authorization, error) {
	var w wireOAuth
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if w.ErrCode != nil && *w.ErrCode != 0 {
		return nil, apierr.New(apierr.KindProvider, "微信授权已失效，请重新扫码")
	}
	if w.OpenID == nil || w.AccessToken == nil {
		return nil, apierr.Decode()
	}
	if *w.OpenID == "" || *w.AccessToken == "" {
		return nil, apierr.New(apierr.KindAuthentication, "服务未返回有效登录凭证")
	}
	return &loginkit.Authorization{OpenID: *w.OpenID, AccessToken: *w.AccessToken}, nil
}
