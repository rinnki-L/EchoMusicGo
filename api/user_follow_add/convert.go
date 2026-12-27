package user_follow_add

import (
	"probe/api/socialkit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// codeAlreadyFollowed 对齐 user_follow_add.rs:46：31702 表示「已关注」。
const codeAlreadyFollowed int64 = 31702

// Convert 是纯函数：对齐 user_follow_add.rs:28-52。
// 成功（status=1/error_code=0）→ following=true，mutual 取 data.is_friend；
// 31702 → following=true/already=true；其余 → business(error_code)。
func Convert(raw []byte) (*FollowChange, *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status == 1 && env.ErrorCode == 0 {
		var mutual *bool
		if obj, ok := env.Data.(map[string]any); ok {
			if v, present := obj["is_friend"]; present {
				if u, ok := jsonutil.Unsigned(v); ok && u <= 0xffffffff {
					mutual = socialkit.Boolean(ptrUint32(uint32(u)))
				}
			}
		}
		return &FollowChange{Following: true, Mutual: mutual, Already: false}, nil
	}
	if env.ErrorCode == codeAlreadyFollowed {
		return &FollowChange{Following: true, Mutual: nil, Already: true}, nil
	}
	return nil, apierr.Business(env.ErrorCode)
}

func ptrUint32(v uint32) *uint32 { return &v }
