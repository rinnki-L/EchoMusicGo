package services

// B3 登录方式编排：QQ / 微信二维码登录。把 6 个端点串成界面临时用得到的「创建二维码 →
// 轮询 → 换取 Kugou 登录态 → 落盘凭证」流程。
//
// 凭证纪律：token/t1 只经 store 0600 文件落盘，绝不进日志或 error 文本；本文件返回的
// error 只来自 api 层（apierr 已保证不含 URL/token）。Provider URL 里的 secret/code
// 也只存在于请求装配内部，错误只给固定文案。

import (
	"context"
	"fmt"
	"time"

	"probe/api/login_openplat"
	"probe/api/login_qq"
	"probe/api/login_qq_qr_check"
	"probe/api/login_qq_qr_create"
	"probe/api/login_wx_check"
	"probe/api/login_wx_create"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// LoginMethodsClient 是登录方式编排需要的最小传输能力：网关请求 + provider 直连。
// *apiutil.Client 天然满足。
type LoginMethodsClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	ProviderRequest(ctx context.Context, method, rawURL string, headers map[string]string) (*apiutil.ProviderResponse, error)
}

// LoginMethodsService 是额外登录方式（密码 / 验证码 / QQ / 微信）的编排入口。
type LoginMethodsService struct {
	st     *store.Store
	client LoginMethodsClient
	now    func() time.Time
	// accounts 是多账号凭证表（store.Schema v4）；为 nil 时退化为单账号。
	accounts *store.Library
}

// NewLoginMethods 构造登录方式服务；st 与 client 均不可为 nil。
func NewLoginMethods(st *store.Store, client LoginMethodsClient) *LoginMethodsService {
	return &LoginMethodsService{st: st, client: client, now: time.Now}
}

// SetAccounts 注入多账号表；保存凭证时同步登记账号并设为当前账号。
func (s *LoginMethodsService) SetAccounts(accounts *store.Library) error {
	if accounts == nil {
		return fmt.Errorf("services: 缺少账号表")
	}
	s.accounts = accounts
	return nil
}

func (s *LoginMethodsService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// QQCreate 申请 QQ 二维码。返回会话材料（供 QQPoll 复用）与 PNG data URL。
func (s *LoginMethodsService) QQCreate(ctx context.Context) (*login_qq_qr_create.Created, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	return login_qq_qr_create.Execute(ctx, s.client)
}

// QQPoll 轮询 QQ 扫码状态。provider_authorized 时立即用 login_qq 换 Kugou 登录态并落盘。
func (s *LoginMethodsService) QQPoll(ctx context.Context, session login_qq_qr_create.Session) (*domain.QrLoginStatus, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	res, err := login_qq_qr_check.Execute(ctx, s.client, login_qq_qr_check.Query{Session: session})
	if err != nil {
		return nil, err
	}
	status := &domain.QrLoginStatus{State: domain.QrLoginState(res.State)}
	if res.State != "provider_authorized" {
		return status, nil
	}
	if res.Authorization == nil {
		return nil, apierr.New(apierr.KindProvider, "QQ授权未返回有效凭证")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	auth, err := login_qq.Execute(ctx, s.client, id, login_qq.Query{Authorization: *res.Authorization})
	if err != nil {
		return nil, err
	}
	if err := s.saveAuthorization(auth); err != nil {
		return nil, err
	}
	status.State = domain.QrStateAuthorized
	status.Authorization = qrAuthorization(auth)
	return status, nil
}

// WXCreate 申请微信二维码。
func (s *LoginMethodsService) WXCreate(ctx context.Context) (*login_wx_create.Session, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	return login_wx_create.Execute(ctx, s.client)
}

// WXPoll 轮询微信扫码状态。provider_code 时用 login_openplat（Authorize→Finish）换登录态并落盘。
func (s *LoginMethodsService) WXPoll(ctx context.Context, key string) (*domain.QrLoginStatus, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	st, err := login_wx_check.Execute(ctx, s.client, login_wx_check.Query{Key: key})
	if err != nil {
		return nil, err
	}
	status := &domain.QrLoginStatus{State: domain.QrLoginState(st.State)}
	if st.State != "provider_code" {
		return status, nil
	}
	if st.Code == nil || *st.Code == "" {
		return nil, apierr.New(apierr.KindProvider, "微信扫码未返回授权码")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	authzAny, err := login_openplat.Execute(ctx, s.client, id, login_openplat.Query{Stage: login_openplat.StageAuthorize, Code: *st.Code})
	if err != nil {
		return nil, err
	}
	authz, ok := authzAny.(*loginkit.Authorization)
	if !ok || authz == nil {
		return nil, apierr.New(apierr.KindInternal, "微信授权响应类型异常")
	}
	finishAny, err := login_openplat.Execute(ctx, s.client, id, login_openplat.Query{Stage: login_openplat.StageFinish, Authorization: *authz})
	if err != nil {
		return nil, err
	}
	auth, ok := finishAny.(*domain.LoginAuthorization)
	if !ok || auth == nil {
		return nil, apierr.New(apierr.KindInternal, "微信登录响应类型异常")
	}
	if err := s.saveAuthorization(auth); err != nil {
		return nil, err
	}
	status.State = domain.QrStateAuthorized
	status.Authorization = qrAuthorization(auth)
	return status, nil
}

func (s *LoginMethodsService) saveAuthorization(auth *domain.LoginAuthorization) error {
	if auth == nil {
		return apierr.New(apierr.KindAuthentication, "服务未返回有效登录凭证")
	}
	creds := store.Credentials{
		UserID:    auth.UserID,
		Token:     auth.Token,
		Nickname:  auth.Nickname,
		AvatarURL: auth.AvatarURL,
	}
	if auth.RefreshCredential != nil {
		creds.RefreshCredential = *auth.RefreshCredential
	}
	creds.SavedAtUnix = uint64(s.now().Unix())
	if err := s.st.Write(store.CredentialsFile, creds, true); err != nil {
		return err
	}
	if s.accounts != nil && creds.UserID != 0 {
		if err := s.accounts.SaveAccount(store.Account{
			UserID:            creds.UserID,
			Token:             creds.Token,
			RefreshCredential: creds.RefreshCredential,
			Nickname:          creds.Nickname,
			AvatarURL:         creds.AvatarURL,
			SavedAtUnix:       creds.SavedAtUnix,
			Active:            true,
		}); err != nil {
			return err
		}
		if err := s.accounts.SetActiveAccount(creds.UserID); err != nil {
			return err
		}
	}
	return nil
}

func qrAuthorization(auth *domain.LoginAuthorization) *domain.QrAuthorization {
	if auth == nil {
		return nil
	}
	return &domain.QrAuthorization{
		UserID:    auth.UserID,
		Token:     auth.Token,
		Nickname:  auth.Nickname,
		AvatarURL: auth.AvatarURL,
	}
}
