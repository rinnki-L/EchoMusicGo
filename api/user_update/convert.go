package user_update

import (
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Acknowledgement 对齐 user_update.rs:23-26。
type Acknowledgement struct {
	Updated bool `json:"updated"`
}

// Convert 是纯函数：对齐 user_update.rs:27-31。上游只做 request::decode +
// success（全局 20018 由 decode 拦截），成功即 updated=true。
func Convert(raw []byte) (*Acknowledgement, *apierr.ApiError) {
	var wire jsonutil.AckEnvelope
	if err := apiutil.Decode(raw, &wire); err != nil {
		return nil, asDecodeError(err)
	}
	if failure := apierr.Success(wire.Status, wire.ErrorCode); failure != nil {
		return nil, failure
	}
	return &Acknowledgement{Updated: true}, nil
}

// asDecodeError 保留 ApiError（含 20018 登录过期），其余按解码失败处理。
func asDecodeError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.Decode()
}
