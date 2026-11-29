package login_token

import (
	"encoding/json"

	"probe/api/loginkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：响应字节 + 已解密的凭据字节 + 期望 userid → AccountSession。
// 对齐 module/login_token.rs:32-61：
//   - error_code==20017 → authentication；
//   - 校验 userid==expected；
//   - 凭据里必须有 token，账号里必须有 t1/secu_params 非空。
//
// 凭据由 Execute 用请求信封的 seed 解密后传入（上游 convert 的 credentials 参数），
// 本函数不碰网络/文件/时钟/全局，保持纯函数属性。
func Convert(raw []byte, credentials []byte, expectedUserID uint64) (*domain.AccountSession, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.ErrorCode == 20017 {
		return nil, apierr.Authentication(20017)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}

	var dataObj any
	if err := jsonutil.Decode(env.Data, &dataObj); err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := dataObj.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	account, err := loginkit.DecodeAccountFields(obj)
	if err != nil {
		return nil, apierr.Decode()
	}

	var cred wireCredentials
	if err := jsonutil.Decode(credentials, &cred); err != nil {
		return nil, apierr.Decode()
	}
	if account.UserID == 0 || account.UserID != expectedUserID ||
		account.T1 == nil || *account.T1 == "" ||
		account.Secu == "" || cred.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "服务未返回有效登录凭证")
	}

	out := &domain.AccountSession{}
	out.UserID = account.UserID
	out.Token = cred.Token
	out.RefreshCredential = *account.T1
	if account.Expiry != nil {
		out.ExpiresAtSeconds = account.Expiry
	}
	out.Nickname = account.Nickname
	out.AvatarURL = account.Pic
	return out, nil
}
