package services

// 账号编排：二维码登录状态机、凭证落盘、登出与令牌刷新。
//
// 上游对应 services/account/QrLoginService.cpp + AccountService.cpp 的职责，
// 这里只做「端点 → 状态 → store.Credentials」的编排，不复制它的 QML 层。
//
// 凭证纪律：Token 只经 store 的 0600 文件落盘，绝不进入日志或 error 文本；
// 本文件返回的 error 只来自 api 层（apierr 已保证不含 URL/token）。

import (
	"context"
	"fmt"
	"time"

	"probe/api/login_qr_check"
	"probe/api/login_qr_key"
	"probe/api/login_token"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// AuthService 是登录/登出的编排入口。零值不可用，必须用 NewAuth。
type AuthService struct {
	st     *store.Store
	client EndpointCaller
	now    func() time.Time
	// accounts 是多账号凭证表（store.Schema v4）。为 nil 时退化为单账号：
	// 只写 credentials.json，不做多账号登记。生产由 SetAccounts 注入。
	accounts *store.Library
}

// NewAuth 构造登录服务；st 与 client 均不可为 nil。
func NewAuth(st *store.Store, client EndpointCaller) *AuthService {
	return &AuthService{st: st, client: client, now: time.Now}
}

// SetClock 注入时间源（测试用）；nil 恢复系统时钟。
func (a *AuthService) SetClock(now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	a.now = now
}

func (a *AuthService) ready() error {
	if a == nil || a.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if a.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Start 申请二维码会话（login_qr_key）。返回 key 与 PNG data URL，
// 调用方据此展示二维码并轮询 Poll。
func (a *AuthService) Start(ctx context.Context) (*domain.QrLoginSession, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(a.st)
	if err != nil {
		return nil, err
	}
	return login_qr_key.Execute(ctx, a.client, id)
}

// Poll 查询扫码状态（login_qr_check）。等待/已扫描/过期都不写盘；
// 只有 authorized 才把凭证以 0600 落盘，随后 Identity 即返回登录态。
func (a *AuthService) Poll(ctx context.Context, key string) (*domain.QrLoginStatus, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(a.st)
	if err != nil {
		return nil, err
	}
	status, err := login_qr_check.Execute(ctx, a.client, id, login_qr_check.Query{Key: key})
	if err != nil {
		return nil, err
	}
	if status != nil && status.State == domain.QrStateAuthorized && status.Authorization != nil {
		if err := a.save(store.Credentials{
			UserID:    status.Authorization.UserID,
			Token:     status.Authorization.Token,
			Nickname:  status.Authorization.Nickname,
			AvatarURL: status.Authorization.AvatarURL,
		}); err != nil {
			return nil, err
		}
	}
	return status, nil
}

// Logout 清除账号凭证，保留设备身份（下次扫码不用重新注册设备）。
func (a *AuthService) Logout() error {
	if a == nil || a.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if err := a.st.Remove(store.CredentialsFile); err != nil {
		return err
	}
	if a.accounts != nil {
		if err := a.accounts.SetActiveAccount(0); err != nil {
			return err
		}
	}
	return nil
}

// Identity 返回当前设备 + 账号合成快照；未登录时 UserID=0、Token 为空。
func (a *AuthService) Identity() (apiutil.Identity, error) {
	if a == nil || a.st == nil {
		return apiutil.Identity{}, fmt.Errorf("services: 缺少存储")
	}
	return Identity(a.st)
}

// Credentials 读取当前凭证；未登录时 found=false。
func (a *AuthService) Credentials() (store.Credentials, bool, error) {
	if a == nil || a.st == nil {
		return store.Credentials{}, false, fmt.Errorf("services: 缺少存储")
	}
	return LoadCredentials(a.st)
}

// Refresh 用 login_token 刷新会话（需要 GUID/MAC/DeviceName，identity 已带）。
// 上游 login_token 若未返回有效 token，保持旧凭证不动并报认证错误。
func (a *AuthService) Refresh(ctx context.Context) (*domain.AccountSession, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(a.st)
	if err != nil {
		return nil, err
	}
	session, err := login_token.Execute(ctx, a.client, id)
	if err != nil {
		return nil, err
	}
	if session == nil || session.UserID == 0 || session.Token == "" {
		return nil, fmt.Errorf("services: 刷新未返回有效登录凭证")
	}
	// 刷新响应可能不带昵称/头像；不要用空值覆盖上一次登录的资料。
	creds := store.Credentials{
		UserID:    session.UserID,
		Token:     session.Token,
		Nickname:  session.Nickname,
		AvatarURL: session.AvatarURL,
	}
	if old, found, err := LoadCredentials(a.st); err == nil && found {
		if creds.Nickname == "" {
			creds.Nickname = old.Nickname
		}
		if creds.AvatarURL == "" {
			creds.AvatarURL = old.AvatarURL
		}
	}
	if session.RefreshCredential != "" {
		creds.RefreshCredential = session.RefreshCredential
	}
	if err := a.save(creds); err != nil {
		return nil, err
	}
	return session, nil
}

// save 以 0600 写入凭证并补齐保存时间；有账号表时同步登记为当前账号。
func (a *AuthService) save(creds store.Credentials) error {
	creds.SavedAtUnix = uint64(a.now().Unix())
	if err := a.st.Write(store.CredentialsFile, creds, true); err != nil {
		return err
	}
	if a.accounts != nil && creds.UserID != 0 {
		if err := a.accounts.SaveAccount(store.Account{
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
		if err := a.accounts.SetActiveAccount(creds.UserID); err != nil {
			return err
		}
	}
	return nil
}
