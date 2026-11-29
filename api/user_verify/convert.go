package user_verify

import (
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

const codeAuthFailure int64 = 35005

// Convert 是纯函数：对齐 user_verify.rs:21-54。
// status==0 && error_code==35005 → authentication 附诊断；
// 其他失败覆盖 message="获取歌曲播放授权失败"；
// auth 必须是非空字符串；valid = (valid==Some(1))。
func Convert(raw []byte) (*UserAuthorization, *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	// 上游 user_verify.rs:24-32：专属认证失败码 + 诊断。
	if env.Status == 0 && env.ErrorCode == codeAuthFailure {
		failure := apierr.Authentication(codeAuthFailure)
		failure.AtServiceResponse("user_authorization_response", env.Status, len(raw))
		return nil, failure
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		failure.Message = "获取歌曲播放授权失败"
		failure.AtServiceResponse("user_authorization_response", env.Status, len(raw))
		return nil, failure
	}
	var data wireData
	if err := jsonutil.FromValue(env.Data, &data); err != nil {
		return nil, apierr.Decode()
	}
	// auth 必须是非空字符串（trim 后非空），数字/对象/null 均失败。
	auth, ok := data.Auth.(string)
	if !ok || strings.TrimSpace(auth) == "" {
		failure := apierr.New(apierr.KindAuthentication, "播放授权无效")
		failure.AtServiceResponse("user_authorization_response", env.Status, len(raw))
		return nil, failure
	}
	valid := data.Valid != nil && *data.Valid == 1
	return &UserAuthorization{Valid: valid, Authorization: auth}, nil
}
