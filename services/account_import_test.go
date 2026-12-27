package services

import (
	"errors"
	"strings"
	"testing"

	"probe/apierr"
	"probe/store"
)

func TestParseAccountImportHeader(t *testing.T) {
	text := "Authorization: userid=221;token=abc123;t1=REFRESH;nickname=Tom;pic=http://a/b.png;expires=1700000000"
	got, err := ParseAccountImport(text)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 221 || got.Token != "abc123" {
		t.Fatalf("userId/token 不符: %+v", got)
	}
	if !got.HasRefreshCredential || got.RefreshCredential != "REFRESH" {
		t.Errorf("t1 未解析: %+v", got)
	}
	if !got.HasNickname || got.Nickname != "Tom" {
		t.Errorf("nickname 未解析: %+v", got)
	}
	if !got.HasAvatarURL || got.AvatarURL != "http://a/b.png" {
		t.Errorf("pic 未解析: %+v", got)
	}
	if !got.HasExpiresAtSeconds || got.ExpiresAtSeconds != 1700000000 {
		t.Errorf("expires 未解析: %+v", got)
	}
}

func TestParseAccountImportHeaderAliases(t *testing.T) {
	got, err := ParseAccountImport("uid=42\ntoken=abc\nusername=Alias")
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 42 || got.Token != "abc" || got.Nickname != "Alias" {
		t.Fatalf("别名解析不符: %+v", got)
	}
}

func TestParseAccountImportHeaderIncomplete(t *testing.T) {
	cases := []string{
		"userid=123",           // 缺 token
		"token=abc",            // 缺 userid
		"userid=0;token=abc",   // userid 非正
		"userid=abc;token=abc", // userid 非数字
	}
	for _, text := range cases {
		if _, err := ParseAccountImport(text); err == nil {
			t.Errorf("%q 应报不完整", text)
		} else {
			var apiErr *apierr.ApiError
			if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindInput {
				t.Errorf("%q kind=%v", text, err)
			}
		}
	}
}

func TestParseAccountImportJSONNested(t *testing.T) {
	text := `{"data":{"userid":456,"token":"T","nickname":"N","pic":"P","t1":"R","expires":99}}`
	got, err := ParseAccountImport(text)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 456 || got.Token != "T" || got.Nickname != "N" || got.AvatarURL != "P" ||
		got.RefreshCredential != "R" || got.ExpiresAtSeconds != 99 {
		t.Fatalf("嵌套 JSON 解析不符: %+v", got)
	}
}

func TestParseAccountImportJSONVariants(t *testing.T) {
	// userId 用字符串；token 存在 account 子对象。
	got, err := ParseAccountImport(`{"userId":"789","account":{"token":"tok"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 789 || got.Token != "tok" {
		t.Fatalf("字符串 userId/account.token 不符合: %+v", got)
	}

	// 顶层扁平。
	if got, err = ParseAccountImport(`{"userid":1,"token":"x","nickname":"me"}`); err != nil {
		t.Fatal(err)
	}
	if got.UserID != 1 || got.Nickname != "me" {
		t.Fatalf("扁平 JSON 不符: %+v", got)
	}
}

func TestParseAccountImportJSONRejects(t *testing.T) {
	cases := []string{
		`not json`,                   // JSON 非法
		`[1,2,3]`,                    // 非对象（以 [ 开头走 header 分支，需以 { 开头才走 JSON）
		`{"userid":1}`,               // 缺 token
		`{"token":"x"}`,              // 缺 userid
		`{"userid":1.5,"token":"x"}`, // 非整数
		`{"userid":-1,"token":"x"}`,  // 非正
		`{}`,                         // 空对象
	}
	for _, text := range cases {
		if _, err := ParseAccountImport(text); err == nil {
			t.Errorf("%q 应报错", text)
		}
	}
}

func TestParseAccountImportEmpty(t *testing.T) {
	if _, err := ParseAccountImport("   "); err == nil {
		t.Fatal("空输入应报错")
	}
	if _, err := ParseAccountImport("\ufeff"); err == nil {
		t.Fatal("仅 BOM 应报错")
	}
}

func TestParseAccountImportBOM(t *testing.T) {
	got, err := ParseAccountImport("\ufeff  {\"userid\":5,\"token\":\"k\"}  ")
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 5 || got.Token != "k" {
		t.Fatalf("BOM 处理不符: %+v", got)
	}
}

func TestImportAccountPersists(t *testing.T) {
	st := openStore(t)
	auth := NewAuth(st, nil)
	// 单账号模式（未 SetAccounts）：落 credentials.json。
	if _, err := auth.ImportAccount("userid=321;token=SECRET;nickname=Z"); err != nil {
		t.Fatal(err)
	}
	creds, found, err := LoadCredentials(st)
	if err != nil || !found {
		t.Fatalf("未落盘凭证: found=%v err=%v", found, err)
	}
	if creds.UserID != 321 || creds.Token != "SECRET" || creds.Nickname != "Z" {
		t.Fatalf("凭证不符: %+v", creds)
	}
}

func TestImportAccountWithAccountsTable(t *testing.T) {
	st := openStore(t)
	lib, err := store.OpenLibrary(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	auth := NewAuth(st, nil)
	if err := auth.SetAccounts(lib); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ImportAccount(`{"userid":555,"token":"T"}`); err != nil {
		t.Fatal(err)
	}
	accs, err := auth.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, acc := range accs {
		if acc.UserID == 555 && acc.Active {
			found = true
		}
	}
	if !found {
		t.Fatalf("导入账号应登记为 active：%+v", accs)
	}
}

// 错误文本不得出现 token。
func TestAccountImportErrorHidesToken(t *testing.T) {
	_, err := ParseAccountImport("token=SUPERSECRET")
	if err == nil {
		t.Fatal("应报不完整")
	}
	if strings.Contains(err.Error(), "SUPERSECRET") {
		t.Fatalf("错误文本泄漏 token: %v", err)
	}
}
