package login_cellphone

import (
	"encoding/json"
	"strconv"

	"probe/api/loginkit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// codeSelectAccount 对齐 module/login_cellphone.rs:116：多账号需要用户选择。
const codeSelectAccount int64 = 34175

// AccountSelection 对齐 login_cellphone.rs:114-135 的
// {"state":"select_account","candidates":[...]} 响应。
type AccountSelection struct {
	State      string      `json:"state"`
	Candidates []Candidate `json:"candidates"`
}

// Candidate 对齐 login_cellphone.rs:126-133 的候选账号行。
type Candidate struct {
	UserID    uint64  `json:"user_id"`
	Nickname  string  `json:"nickname"`
	AvatarURL string  `json:"avatar_url"`
	Username  string  `json:"username"`
	AppID     *uint64 `json:"app_id"`
}

// wireCandidates 对齐 login_cellphone.rs:102-112。
type wireCandidates struct {
	InfoList []wireCandidate `json:"info_list"`
}

// wireCandidate 对齐 login_cellphone.rs:105-125：userid 是必填 scalar，
// 其余文本字段宽容，appid 可选。userid 用指针以区分「缺失」与合法的 0。
type wireCandidate struct {
	UserID   *uint64 `json:"userid"`
	Nickname string  `json:"nickname"`
	Username string  `json:"username"`
	Pic      string  `json:"pic"`
	AppID    *uint64 `json:"appid"`
}

// Convert 是纯函数：对齐 login_cellphone.rs:113-136。
// error_code==34175 时先解析候选账号（业务失败语义），否则按统一登录回包
// 解密凭据。成功返回 *domain.LoginAuthorization，多账号返回 *AccountSelection。
func Convert(raw []byte, seed string) (any, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.ErrorCode == codeSelectAccount {
		var data wireCandidates
		if err := jsonutil.Decode(env.Data, &data); err != nil {
			return nil, apierr.Decode()
		}
		candidates := make([]Candidate, 0, len(data.InfoList))
		for _, item := range data.InfoList {
			if item.UserID == nil {
				return nil, apierr.Decode()
			}
			userID := *item.UserID
			name := item.Nickname
			if name == "" {
				name = item.Username
			}
			if name == "" {
				name = strconv.FormatUint(userID, 10)
			}
			candidates = append(candidates, Candidate{
				UserID:    userID,
				Nickname:  name,
				AvatarURL: item.Pic,
				Username:  item.Username,
				AppID:     item.AppID,
			})
		}
		return &AccountSelection{State: "select_account", Candidates: candidates}, nil
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	return loginkit.DecodeLoginResponse(raw, seed)
}
