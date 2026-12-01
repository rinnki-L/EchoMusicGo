package login_device_kick

import (
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// codeLoginExpired 对齐 login_device_kick.rs:23-26。
const codeLoginExpired int64 = 20018

// Acknowledgement 对齐 login_device_kick.rs:28-30。
type Acknowledgement struct {
	Removed bool `json:"removed"`
}

// Convert 是纯函数：对齐 login_device_kick.rs:31-39：20018 → authentication；
// 业务成功即 removed=true（服务端不返回额外载荷）。
func Convert(raw []byte) (*Acknowledgement, *apierr.ApiError) {
	var wire jsonutil.AckEnvelope
	if err := apiutil.Decode(raw, &wire); err != nil {
		return nil, asDecodeError(err)
	}
	if wire.ErrorCode == codeLoginExpired {
		return nil, apierr.Authentication(codeLoginExpired)
	}
	if failure := apierr.Success(wire.Status, wire.ErrorCode); failure != nil {
		return nil, failure
	}
	return &Acknowledgement{Removed: true}, nil
}

// asDecodeError 保留 ApiError（含 20018 登录过期），其余按解码失败处理。
func asDecodeError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.Decode()
}
