package services

// W5：密码登录 / 手机验证码登录编排。把「设备身份 → 登录端点 → 凭证落盘」
// 串成 UI 可直接调用的服务方法；验证码登录的 34175 多账号分支返回候选列表，
// 由界面选择后再带 user_id 提交一次。
//
// 凭证纪律：密码、短信验证码、token、t1 只存在于请求装配或 0600 凭证文件里，
// 绝不进入日志或 error 文本。

import (
	"context"
	"errors"

	"probe/api/captcha_sent"
	"probe/api/get_verify_info"
	"probe/api/login"
	"probe/api/login_cellphone"
	"probe/apiutil"
	"probe/domain"
)

// SMSLoginOutcome 是验证码登录的两种结果：授权成功（Authorization 非 nil）
// 或多账号候选（Candidates 非空）。
type SMSLoginOutcome struct {
	Authorization *domain.LoginAuthorization
	Candidates    []login_cellphone.Candidate
}

// PasswordLogin 对齐 module/login.rs 的编排：取当前设备身份（清空账号）→
// POST /v9/login_by_pwd → 保存凭证。
func (s *LoginMethodsService) PasswordLogin(ctx context.Context, username, password string) (*domain.LoginAuthorization, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	auth, err := login.Execute(ctx, s.client, id, login.Query{Username: username, Password: password})
	if err != nil {
		return nil, err
	}
	if err := s.saveAuthorization(auth); err != nil {
		return nil, err
	}
	return auth, nil
}

// SendSMSCode 发送手机验证码（module/captcha_sent.rs）。
func (s *LoginMethodsService) SendSMSCode(ctx context.Context, mobile string) error {
	if err := s.ready(); err != nil {
		return err
	}
	id, err := Identity(s.st)
	if err != nil {
		return err
	}
	_, err = captcha_sent.Execute(ctx, s.client, id, captcha_sent.Query{Mobile: mobile})
	return err
}

// SMSLogin 提交手机验证码（module/login_cellphone.rs）；userID 非 nil 时表示
// 用户在 34175 候选列表里选定了一个账号。授权成功即保存凭证。
func (s *LoginMethodsService) SMSLogin(ctx context.Context, mobile, code string, userID *uint64) (*SMSLoginOutcome, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	result, err := login_cellphone.Execute(ctx, s.client, id, login_cellphone.Query{Mobile: mobile, Code: code, UserID: userID})
	if err != nil {
		return nil, err
	}
	switch value := result.(type) {
	case *domain.LoginAuthorization:
		if err := s.saveAuthorization(value); err != nil {
			return nil, err
		}
		return &SMSLoginOutcome{Authorization: value}, nil
	case *login_cellphone.AccountSelection:
		if value == nil {
			return nil, errors.New("services: 验证码登录返回空候选")
		}
		return &SMSLoginOutcome{Candidates: value.Candidates}, nil
	default:
		return nil, errors.New("services: 验证码登录返回类型异常")
	}
}

// VerificationInfo 拉取账号安全验证配置（module/get_verify_info.rs）。
// 登录挑战源自匿名登录请求：上游 ApiClient 用原请求的 identity 查询，
// 这里同样清空账号字段，只保留设备快照（get_verify_info 的 userid 为 0）。
func (s *LoginMethodsService) VerificationInfo(ctx context.Context, eventID string) (*domain.VerificationConfiguration, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return get_verify_info.Execute(ctx, s.client, id.Apply(apiutil.DeviceOnly), get_verify_info.Query{EventID: eventID})
}
