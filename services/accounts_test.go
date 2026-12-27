package services

import (
	"testing"

	"probe/store"
)

func TestMultiAccountBackfillAndSwitch(t *testing.T) {
	st := loginStore(t) // credentials.json = user 900001 / TOK
	lib, err := store.OpenLibrary(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	a := NewAuth(st, &fakeClient{})
	if err := a.SetAccounts(lib); err != nil {
		t.Fatal(err)
	}
	accounts, err := a.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].UserID != 900001 || !accounts[0].Active {
		t.Fatalf("backfill accounts=%+v", accounts)
	}

	// 预置第二个账号，切换过去。
	if err := lib.SaveAccount(store.Account{UserID: 2, Token: "T2", Nickname: "B"}); err != nil {
		t.Fatal(err)
	}
	if err := a.SwitchAccount(2); err != nil {
		t.Fatal(err)
	}
	creds, found, err := a.Credentials()
	if err != nil || !found {
		t.Fatalf("after switch found=%v err=%v", found, err)
	}
	if creds.UserID != 2 || creds.Token != "T2" {
		t.Fatalf("active creds=%+v", creds)
	}
	// active 标记应跟随。
	acc, _, _ := lib.Account(2)
	if !acc.Active {
		t.Fatal("account 2 should be active")
	}
}

func TestMultiAccountDeleteActiveLogsOut(t *testing.T) {
	st := loginStore(t)
	lib, err := store.OpenLibrary(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	a := NewAuth(st, &fakeClient{})
	if err := a.SetAccounts(lib); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteAccount(900001); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := a.Credentials(); found {
		t.Fatal("删除当前账号后应登出")
	}
}

func TestMultiAccountUnsupportedWithoutTable(t *testing.T) {
	st := loginStore(t)
	a := NewAuth(st, &fakeClient{})
	if err := a.SwitchAccount(1); err == nil {
		t.Fatal("未注入账号表时应返回 unsupported")
	}
}

// 已存在的账号在 SetAccounts 时必须用 credentials.json 的 token/refresh/nickname
// 覆盖刷新，而不是只 SetActive 保留旧令牌。
func TestSetAccountsRefreshesExistingToken(t *testing.T) {
	st := loginStore(t) // credentials.json = user 900001 / TOK
	lib, err := store.OpenLibrary(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	// 预置同 user_id 的旧令牌记录（模拟上次运行遗留的过期 token）。
	if err := lib.SaveAccount(store.Account{
		UserID: 900001, Token: "STALE", RefreshCredential: "OLDREFRESH", Nickname: "旧名",
	}); err != nil {
		t.Fatal(err)
	}

	a := NewAuth(st, &fakeClient{})
	if err := a.SetAccounts(lib); err != nil {
		t.Fatal(err)
	}

	acc, found, err := lib.Account(900001)
	if err != nil || !found {
		t.Fatalf("account missing: found=%v err=%v", found, err)
	}
	if acc.Token != "TOK" {
		t.Fatalf("已存在账号 token 未刷新: %q，应为 TOK", acc.Token)
	}
	if acc.RefreshCredential != "" {
		t.Fatalf("refresh 应被 credentials 覆盖为空，实际 %q", acc.RefreshCredential)
	}
	if !acc.Active {
		t.Fatal("应设为 active")
	}
	// upsert 不应新增重复行。
	all, err := lib.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Fatalf("upsert 不应新增记录，账号数=%d", len(all))
	}
}
