package login_qr_key

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 → 稳定 DTO。
// 对齐 module/login_qr_key.rs:16-25：Envelope<Value> 严格 status/error_code，
// data 用 from_value 宽容解码（scalar/text 语义）。
func Convert(raw []byte) (*domain.QrLoginSession, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	var d wireSession
	if err := jsonutil.Decode(env.Data, &d); err != nil {
		return nil, apierr.Decode()
	}
	return &domain.QrLoginSession{Key: d.QRCode, ImageDataURL: d.QRCodeImg}, nil
}
