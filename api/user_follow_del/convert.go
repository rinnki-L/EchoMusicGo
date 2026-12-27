package user_follow_del

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 user_follow_del.rs:33-44：AckEnvelope 成功 → following=false。
func Convert(raw []byte) (*FollowChange, *apierr.ApiError) {
	var w jsonutil.AckEnvelope
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	return &FollowChange{Following: false, Mutual: nil, Already: false}, nil
}
