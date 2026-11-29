package login

import (
	"probe/api/loginkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 + 请求信封 seed → LoginAuthorization。
// 对齐 module/login.rs:117-135：
//   - 失败时从 data/error/message/msg 找 ≤1024 的字符串覆盖 message（绝不展示对象/凭证）；
//   - 成功走 authorization()（凭据解密 + 回退）。
func Convert(raw []byte, seed string) (*domain.LoginAuthorization, error) {
	var wire wireEnvelope
	if err := jsonutil.Decode(raw, &wire); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(wire.Status, wire.ErrorCode); failure != nil {
		if failure.Kind == apierr.KindBusiness {
			for _, value := range []any{wire.Data, wire.Error, wire.Message, wire.Msg} {
				if s, ok := value.(string); ok {
					trimmed := trimSpace(s)
					if trimmed != "" && len(trimmed) <= 1024 {
						failure.Message = trimmed
						break
					}
				}
			}
		}
		return nil, failure
	}

	obj, ok := wire.Data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	account, err := loginkit.DecodeAccountFields(obj)
	if err != nil {
		return nil, apierr.Decode()
	}
	secret, err := loginkit.DecodeSecret(account.Secu, account.Token, seed)
	if err != nil {
		return nil, err
	}
	return loginkit.AssembleAuthorization(account, secret)
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\v' || b == '\f'
}
