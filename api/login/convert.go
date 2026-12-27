package login

import (
	"encoding/json"
	"strings"

	"probe/api/loginkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// wireEnvelope 对齐 module/login.rs:18-31 的 Wire：status/error_code 走 scalar，
// data/error/message/msg 原样保留（业务失败文案可能藏在任一字段）。
type wireEnvelope struct {
	Status    *uint32         `json:"status"`
	ErrorCode *int64          `json:"error_code"`
	Data      json.RawMessage `json:"data"`
	Error     json.RawMessage `json:"error"`
	Message   json.RawMessage `json:"message"`
	Msg       json.RawMessage `json:"msg"`
}

// Convert 是纯函数：响应字节 + 本次登录信封 seed → LoginAuthorization。
// 对齐 module/login.rs:101-132：
//   - 业务失败时，从 data/error/message/msg 里取第一个非空且不超过 1024 字节的
//     字符串作为错误文案（绝不展示对象或加密凭据）；
//   - 成功时复用 loginkit 的 WireAccount → DecodeSecret → AssembleAuthorization。
func Convert(raw []byte, seed string) (*domain.LoginAuthorization, error) {
	var wire wireEnvelope
	if err := jsonutil.Decode(raw, &wire); err != nil || wire.Status == nil || wire.ErrorCode == nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(*wire.Status, *wire.ErrorCode); failure != nil {
		if failure.Kind == apierr.KindBusiness {
			if message := firstBoundedText(wire.Data, wire.Error, wire.Message, wire.Msg); message != "" {
				failure.Message = message
			}
		}
		return nil, failure
	}
	return loginkit.DecodeLoginResponse(raw, seed)
}

// firstBoundedText 对齐 login.rs:110-124：只接受字符串值，trim 后非空且
// 字节长度 ≤ 1024；顺序是 data → error → message → msg。
func firstBoundedText(values ...json.RawMessage) string {
	for _, raw := range values {
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			continue
		}
		text = strings.TrimSpace(text)
		if text != "" && len(text) <= 1024 {
			return text
		}
	}
	return ""
}
