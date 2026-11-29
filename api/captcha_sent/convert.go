package captcha_sent

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 module/captcha_sent.rs:13-17（AckEnvelope → {"sent":true}）。
func Convert(raw []byte) (*Result, error) {
	var env jsonutil.AckEnvelope
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	return &Result{Sent: true}, nil
}
