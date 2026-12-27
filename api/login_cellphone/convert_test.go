package login_cellphone

import (
	"testing"

	"probe/apierr"
	"probe/domain"
)

func TestConvertSelection(t *testing.T) {
	raw := []byte(`{"status":0,"error_code":34175,"data":{"info_list":[{"userid":11,"nickname":"小明","username":"ming","pic":"http://a","appid":2},{"userid":12,"username":"alice"},{"userid":13,"nickname":"","username":""}]}}`)
	got, err := Convert(raw, "seed")
	if err != nil {
		t.Fatal(err)
	}
	sel, ok := got.(*AccountSelection)
	if !ok {
		t.Fatalf("类型=%T，期望 *AccountSelection", got)
	}
	if sel.State != "select_account" || len(sel.Candidates) != 3 {
		t.Fatalf("选择结果不符: %+v", sel)
	}
	if sel.Candidates[0].UserID != 11 || sel.Candidates[0].Nickname != "小明" ||
		sel.Candidates[0].Username != "ming" || sel.Candidates[0].AvatarURL != "http://a" ||
		sel.Candidates[0].AppID == nil || *sel.Candidates[0].AppID != 2 {
		t.Fatalf("候选 0 不符: %+v", sel.Candidates[0])
	}
	if sel.Candidates[1].Nickname != "alice" || sel.Candidates[1].AvatarURL != "" {
		t.Fatalf("昵称应回退 username: %+v", sel.Candidates[1])
	}
	if sel.Candidates[2].Nickname != "13" {
		t.Fatalf("昵称应回退 userid: %+v", sel.Candidates[2])
	}
}

func TestConvertSelectionEmptyList(t *testing.T) {
	raw := []byte(`{"status":0,"error_code":34175,"data":{}}`)
	got, err := Convert(raw, "seed")
	if err != nil {
		t.Fatal(err)
	}
	sel := got.(*AccountSelection)
	if sel.Candidates == nil || len(sel.Candidates) != 0 {
		t.Fatalf("空候选应为零长切片: %+v", sel.Candidates)
	}
}

func TestConvertSelectionMalformed(t *testing.T) {
	for _, raw := range []string{
		`{"status":0,"error_code":34175,"data":null}`,
		`{"status":0,"error_code":34175,"data":{"info_list":[{"nickname":"x"}]}}`,
	} {
		if _, err := Convert([]byte(raw), "seed"); err == nil || err.(*apierr.ApiError).Kind != apierr.KindDecode {
			t.Fatalf("期望 decode，实际 %v", err)
		}
	}
}

func TestConvertSuccess(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":7,"token":"tok","t1":"refresh","nickname":"昵称","pic":"http://a"}}`)
	got, err := Convert(raw, "seed")
	if err != nil {
		t.Fatal(err)
	}
	auth, ok := got.(*domain.LoginAuthorization)
	if !ok {
		t.Fatalf("类型=%T，期望 *domain.LoginAuthorization", got)
	}
	if auth.UserID != 7 || auth.Token != "tok" || auth.Nickname != "昵称" ||
		auth.RefreshCredential == nil || *auth.RefreshCredential != "refresh" {
		t.Fatalf("授权字段不符: %+v", auth)
	}
}

func TestConvertErrors(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		kind string
	}{
		{"malformed", `{`, apierr.KindDecode},
		{"business", `{"status":0,"error_code":34173,"data":{}}`, apierr.KindBusiness},
		{"null data success", `{"status":1,"error_code":0,"data":null}`, apierr.KindDecode},
		{"zero user", `{"status":1,"error_code":0,"data":{"token":"t"}}`, apierr.KindAuthentication},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw), "seed")
			if err == nil || err.(*apierr.ApiError).Kind != tc.kind {
				t.Fatalf("kind=%v want %s", err, tc.kind)
			}
		})
	}
}
