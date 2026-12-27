package user_follow_chat

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 user_follow_chat.rs:38-43。
// status/errcode 严格解码；成功（status=1/errcode=0）后 data（object 语义）→ Data。
func Convert(raw []byte) (*Data, *apierr.ApiError) {
	var env jsonutil.ErrcodeEnvelope[any]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.Errcode); failure != nil {
		return nil, failure
	}
	var d Data
	if m, ok := env.Data.(map[string]any); ok {
		if err := jsonutil.FromValue(m, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	return &d, nil
}
