package user_info

import (
	"encoding/json"

	"probe/api/userkit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → 只含四字段的 UserIdentity。
// 对齐 user_info.rs:42-53；phone/token 等联系人与凭证字段不进入 wire，天然丢弃。
func Convert(raw []byte) (*UserIdentity, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(env.Data) > 0 {
		if err := jsonutil.Decode(env.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	return &UserIdentity{
		StudentStatus:     d.StudentStatus,
		StudentSchool:     d.StudentSchool,
		StudentExpireTime: d.StudentExpireTime,
		Tags:              userkit.IdentityLabels(d.Tags),
	}, nil
}
