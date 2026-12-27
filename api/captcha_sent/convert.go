package captcha_sent

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 module/captcha_sent.rs:13-22：
// AckEnvelope 业务成功 → {"sent":true}。
func Convert(raw []byte) (*Acknowledgement, error) {
	var wire jsonutil.AckEnvelope
	if err := jsonutil.Decode(raw, &wire); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(wire.Status, wire.ErrorCode); failure != nil {
		return nil, failure
	}
	return &Acknowledgement{Sent: true}, nil
}
