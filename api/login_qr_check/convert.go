package login_qr_check

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 → 稳定 DTO。
// 对齐 module/login_qr_check.rs:30-66。
func Convert(raw []byte) (*domain.QrLoginStatus, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}

	var state wireState
	if err := jsonutil.Decode(env.Data, &state); err != nil {
		return nil, apierr.Decode()
	}
	status, ok := jsonutil.ExactUnsigned(state.Status)
	if !ok {
		return nil, apierr.Decode()
	}

	switch status {
	case 0:
		return &domain.QrLoginStatus{State: domain.QrStateExpired}, nil
	case 1:
		return &domain.QrLoginStatus{State: domain.QrStateWaiting}, nil
	case 2:
		return &domain.QrLoginStatus{State: domain.QrStateScanned}, nil
	case 4:
		var auth wireAuthorization
		if err := jsonutil.Decode(env.Data, &auth); err != nil {
			return nil, apierr.Decode()
		}
		userID, ok := jsonutil.ExactUnsigned(auth.UserID)
		if !ok || userID == 0 || auth.Token == "" {
			return nil, apierr.New(apierr.KindAuthentication, "服务未返回有效登录凭证")
		}
		authorization := new(domain.QrAuthorization)
		authorization.UserID = userID
		authorization.Token = auth.Token
		authorization.Nickname = auth.Nickname
		authorization.AvatarURL = auth.Pic
		return &domain.QrLoginStatus{State: domain.QrStateAuthorized, Authorization: authorization}, nil
	default:
		// 其他 status → business（对齐 module/login_qr_check.rs:64）。
		return nil, apierr.Business(int64(status))
	}
}
