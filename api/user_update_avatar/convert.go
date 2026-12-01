package user_update_avatar

import (
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// codeReviewPending 对齐 user_update_avatar.rs:31-34：审核确认码。
const codeReviewPending int64 = 34236

// avatarBaseURL 对齐 user_update_avatar.rs:40-43：头像 CDN 前缀。
const avatarBaseURL = "http://c1.kgimg.com/v2/kugouicon/"

// AvatarUpdate 对齐 user_update_avatar.rs:26-30。
type AvatarUpdate struct {
	AvatarURL     string `json:"avatar_url"`
	ReviewPending bool   `json:"review_pending"`
}

// Convert 是纯函数：对齐 user_update_avatar.rs:35-46。
// 34236 表示已提交待审核：不当作业务成功，也不当作失败；其余码走 success 校验。
func Convert(raw []byte, file string) (*AvatarUpdate, *apierr.ApiError) {
	var wire jsonutil.AckEnvelope
	if err := apiutil.Decode(raw, &wire); err != nil {
		return nil, asDecodeError(err)
	}
	reviewPending := wire.ErrorCode == codeReviewPending
	if !reviewPending {
		if failure := apierr.Success(wire.Status, wire.ErrorCode); failure != nil {
			return nil, failure
		}
	}
	return &AvatarUpdate{
		AvatarURL:     avatarBaseURL + file,
		ReviewPending: reviewPending,
	}, nil
}

// asDecodeError 保留 ApiError（含 20018 登录过期），其余按解码失败处理。
func asDecodeError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.Decode()
}
