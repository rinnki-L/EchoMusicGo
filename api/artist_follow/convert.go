package artist_follow

import (
	"probe/api/socialkit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 artist_follow.rs:21-40。
// 成功判定是「status==1 或 code==200 或 error_code==0」任一成立（源码 action
// 的成功可选分支）；否则 business(error_code.or(code).unwrap_or(0))。
func Convert(raw []byte) (*FollowState, *apierr.ApiError) {
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	status, ok := socialkit.StrictUint32(obj, "status")
	if !ok {
		return nil, apierr.Decode()
	}
	code, ok := socialkit.StrictInt64(obj, "code")
	if !ok {
		return nil, apierr.Decode()
	}
	errorCode, ok := socialkit.StrictInt64(obj, "error_code")
	if !ok {
		return nil, apierr.Decode()
	}
	if !(status != nil && *status == 1) && !(code != nil && *code == 200) && !(errorCode != nil && *errorCode == 0) {
		business := int64(0)
		if errorCode != nil {
			business = *errorCode
		} else if code != nil {
			business = *code
		}
		return nil, apierr.Business(business)
	}
	return &FollowState{Following: true}, nil
}
