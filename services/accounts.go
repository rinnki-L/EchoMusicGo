package services

// 多账号切换：在 store 的 accounts 表（Schema v4）上做登记、切换、删除。
//
// 单一事实：当前会话始终以 credentials.json（0600）为准（Identity 读它）；
// accounts 表保存全部账号 + active 标记。切换 = 把目标账号写回 credentials.json
// 并把 active 指向它。凭证 err 一律不含 token（apierr 保证）。

import (
	"fmt"

	"probe/apierr"
	"probe/store"
)

// SetAccounts 注入多账号表；并把既有单账号凭证回填进账号表（迁移兼容）。
func (a *AuthService) SetAccounts(lib *store.Library) error {
	if a == nil || a.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	a.accounts = lib
	if lib == nil {
		return nil
	}
	creds, found, err := LoadCredentials(a.st)
	if err != nil {
		return err
	}
	if !found || creds.UserID == 0 || creds.Token == "" {
		return nil
	}
	// 用当前 credentials.json 覆盖账号表（token/refresh/nickname/avatar/时间）：
	// 既回填首次迁移，也在每次启动时刷新已存在账号的令牌，避免沿用过期的旧
	// token。SaveAccount 是 upsert（ON CONFLICT(user_id) DO UPDATE），不会新增
	// 重复行，也不改动 active（随后由 SetActiveAccount 统一修正）。
	if err := lib.SaveAccount(store.Account{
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
	return lib.SetActiveAccount(creds.UserID)
}

// Accounts 列出全部已保存账号（不含凭证）。没有多账号表时退化为一元列表。
func (a *AuthService) Accounts() ([]store.AccountSummary, error) {
	if a == nil || a.st == nil {
		return nil, fmt.Errorf("services: 缺少存储")
	}
	if a.accounts != nil {
		list, err := a.accounts.Accounts()
		if err != nil {
			return nil, err
		}
		out := make([]store.AccountSummary, 0, len(list))
		for _, acc := range list {
			out = append(out, store.AccountSummary{
				UserID: acc.UserID, Nickname: acc.Nickname, AvatarURL: acc.AvatarURL,
				SavedAtUnix: acc.SavedAtUnix, Active: acc.Active,
			})
		}
		return out, nil
	}
	creds, found, err := LoadCredentials(a.st)
	if err != nil || !found || creds.UserID == 0 {
		return nil, err
	}
	return []store.AccountSummary{{
		UserID: creds.UserID, Nickname: creds.Nickname, AvatarURL: creds.AvatarURL,
		SavedAtUnix: creds.SavedAtUnix, Active: true,
	}}, nil
}

// SwitchAccount 把指定账号设为当前会话（写回 credentials.json 并刷新 active）。
func (a *AuthService) SwitchAccount(userID uint64) error {
	if a == nil || a.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if a.accounts == nil {
		return apierr.New(apierr.KindUnsupported, "当前版本未启用多账号")
	}
	if userID == 0 {
		return apierr.New(apierr.KindInput, "账号无效")
	}
	acc, found, err := a.accounts.Account(userID)
	if err != nil {
		return err
	}
	if !found {
		return apierr.New(apierr.KindInput, "账号不存在")
	}
	creds := store.Credentials{
		UserID:            acc.UserID,
		Token:             acc.Token,
		RefreshCredential: acc.RefreshCredential,
		Nickname:          acc.Nickname,
		AvatarURL:         acc.AvatarURL,
		// 保留账号原始登录时间，让自动续期按真实基准推算（不要用切换时刻覆盖）。
		SavedAtUnix: acc.SavedAtUnix,
	}
	if err := a.st.Write(store.CredentialsFile, creds, true); err != nil {
		return err
	}
	return a.accounts.SetActiveAccount(userID)
}

// DeleteAccount 删除一个账号；若删的是当前账号则同时登出（清空 credentials.json）。
func (a *AuthService) DeleteAccount(userID uint64) error {
	if a == nil || a.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if a.accounts == nil {
		return apierr.New(apierr.KindUnsupported, "当前版本未启用多账号")
	}
	if userID == 0 {
		return apierr.New(apierr.KindInput, "账号无效")
	}
	creds, found, err := LoadCredentials(a.st)
	if err != nil {
		return err
	}
	active := found && creds.UserID == userID
	if err := a.accounts.DeleteAccount(userID); err != nil {
		return err
	}
	if active {
		if err := a.st.Remove(store.CredentialsFile); err != nil {
			return err
		}
		return a.accounts.SetActiveAccount(0)
	}
	return nil
}
