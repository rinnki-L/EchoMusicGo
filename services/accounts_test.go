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
