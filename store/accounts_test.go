package store

import "testing"

func TestAccountsMultiCredentialRoundTrip(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	if err := lib.SaveAccount(Account{UserID: 1, Token: "t1", Nickname: "A", SavedAtUnix: 100}); err != nil {
		t.Fatal(err)
	}
	if err := lib.SaveAccount(Account{UserID: 2, Token: "t2", Nickname: "B", SavedAtUnix: 200}); err != nil {
		t.Fatal(err)
	}
	if err := lib.SetActiveAccount(2); err != nil {
		t.Fatal(err)
	}
	list, err := lib.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("accounts=%d", len(list))
	}
	// 倒序：saved_at 大的在前。
	if list[0].UserID != 2 || !list[0].Active || list[0].Token != "t2" {
		t.Fatalf("first=%+v", list[0])
	}
	if list[1].UserID != 1 || list[1].Active {
		t.Fatalf("second=%+v", list[1])
	}

	acc, found, err := lib.Account(1)
	if err != nil || !found || acc.Token != "t1" {
		t.Fatalf("account(1)=%+v found=%v err=%v", acc, found, err)
	}
	if err := lib.DeleteAccount(1); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := lib.Account(1); found {
		t.Fatal("delete failed")
	}
}

func TestAccountsUpsertKeepsActiveFlag(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	if err := lib.SaveAccount(Account{UserID: 1, Token: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := lib.SetActiveAccount(1); err != nil {
		t.Fatal(err)
	}
	// 再存同账号（新 token）：active 标记不应被 SaveAccount 重置。
	if err := lib.SaveAccount(Account{UserID: 1, Token: "new", Nickname: "N"}); err != nil {
		t.Fatal(err)
	}
	acc, _, err := lib.Account(1)
	if err != nil {
		t.Fatal(err)
	}
	if acc.Token != "new" || acc.Nickname != "N" || !acc.Active {
		t.Fatalf("account=%+v", acc)
	}
}
