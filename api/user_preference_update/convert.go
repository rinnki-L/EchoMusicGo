package user_preference_update

import (
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 user_preference_update.rs:24-28。
// 信封成功即更新成功（data 可能是空串，不参与判定）。
func Convert(raw []byte) (*Acknowledgement, *apierr.ApiError) {
	var env jsonutil.AckEnvelope
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	return &Acknowledgement{Updated: true}, nil
}
