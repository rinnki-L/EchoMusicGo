package login_cellphone

import (
	"encoding/json"
	"strconv"

	"probe/api/loginkit"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 + 请求信封 seed → Result。
// 对齐 module/login_cellphone.rs:124-147：
//   - {{SECRET_c4rm1s3s}} → 选号候选（含 userid=0 的候选也保留）；
//   - 否则 success 校验后走 authorization()（凭据解密 + 回退）。
func Convert(raw []byte, seed string) (*Result, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.ErrorCode == 34175 {
		var dataObj any
		if err := jsonutil.Decode(env.Data, &dataObj); err != nil {
			return nil, apierr.Decode()
		}
		obj, ok := dataObj.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		candidates, err := jsonutil.List[wireCandidate](obj["info_list"])
		if err != nil {
			return nil, apierr.Decode()
		}
		sa := &SelectAccount{}
		for _, c := range candidates {
			name := c.Nickname
			if name == "" {
				name = c.Username
			}
			if name == "" {
				name = strconv.FormatUint(c.UserID, 10)
			}
			cand := Candidate{}
			cand.UserID = c.UserID
			cand.Nickname = name
			cand.AvatarURL = c.Pic
			cand.Username = c.Username
			cand.AppID = c.AppID
			sa.Candidates = append(sa.Candidates, cand)
		}
		return &Result{SelectAccount: sa}, nil
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}

	var dataObj any
	if err := jsonutil.Decode(env.Data, &dataObj); err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := dataObj.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	account, err := loginkit.DecodeAccountFields(obj)
	if err != nil {
		return nil, apierr.Decode()
	}
	secret, err := loginkit.DecodeSecret(account.Secu, account.Token, seed)
	if err != nil {
		return nil, err
	}
	auth, err := loginkit.AssembleAuthorization(account, secret)
	if err != nil {
		return nil, err
	}
	return &Result{Authorization: auth}, nil
}
