package login_cellphone

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"testing"

	"probe/apiutil"
	"probe/apierr"
)

func encryptCredentials(t *testing.T, secret map[string]any, seed string) string {
	t.Helper()
	plain, _ := json.Marshal(secret)
	sum := md5.Sum([]byte(seed))
	key := hex.EncodeToString(sum[:])
	out, err := apiutil.Aes256Hex(plain, []byte(key), []byte(key[16:]))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestConvertPlainToken(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":42,"token":"unit-token","nickname":"n","pic":"p"}}`)
	got, err := Convert(raw, "unused")
	if err != nil {
		t.Fatal(err)
	}
	if got.Authorization == nil || got.Authorization.UserID != 42 || got.Authorization.Token != "unit-token" {
		t.Fatalf("auth mismatch: %+v", got)
	}
	if got.Authorization.RefreshCredential != nil || got.Authorization.ExpiresAtSeconds != nil {
		t.Errorf("should not fabricate refresh/expiry: %+v", got.Authorization)
	}
}

func TestConvertEncryptedCredentials(t *testing.T) {
	seed := "unit-only"
	secu := encryptCredentials(t, map[string]any{"token": "unit-token", "t1": "unit-refresh"}, seed)
	raw, _ := json.Marshal(map[string]any{"status": 1, "error_code": 0,
		"data": map[string]any{"userid": 17, "nickname": "test", "pic": "", "secu_params": secu}})
	got, err := Convert(raw, seed)
	if err != nil {
		t.Fatal(err)
	}
	if got.Authorization.UserID != 17 || got.Authorization.Token != "unit-token" ||
		got.Authorization.RefreshCredential == nil || *got.Authorization.RefreshCredential != "unit-refresh" {
		t.Fatalf("auth mismatch: %+v", got.Authorization)
	}
	if _, err := Convert(raw, "wrong-seed"); err == nil {
		t.Error("wrong seed should fail")
	}
}

func TestConvertSelectAccount(t *testing.T) {
	raw := []byte(`{"status":0,"error_code":34175,"data":{"info_list":[{"userid":42,"username":"account","pic":""}]}}`)
	got, err := Convert(raw, "unused")
	if err != nil {
		t.Fatal(err)
	}
	if got.SelectAccount == nil || len(got.SelectAccount.Candidates) != 1 {
		t.Fatalf("candidates mismatch: %+v", got)
	}
	c := got.SelectAccount.Candidates[0]
	if c.UserID != 42 || c.Nickname != "account" || c.AvatarURL != "" {
		t.Errorf("candidate mismatch: %+v", c)
	}
	// userid=0 候选也保留（对齐上游 is_ok 断言）。
	raw2 := []byte(`{"status":0,"error_code":34175,"data":{"info_list":[{"userid":0}]}}`)
	if _, err := Convert(raw2, "unused"); err != nil {
		t.Errorf("userid=0 candidate should be kept: %v", err)
	}
}

func TestConvertCandidateNameFallback(t *testing.T) {
	raw := []byte(`{"status":0,"error_code":34175,"data":{"info_list":[{"userid":99,"nickname":"nick"},{"userid":100,"username":"user"}]}}`)
	got, err := Convert(raw, "unused")
	if err != nil {
		t.Fatal(err)
	}
	if got.SelectAccount.Candidates[0].Nickname != "nick" || got.SelectAccount.Candidates[1].Nickname != "user" {
		t.Errorf("name fallback mismatch: %+v", got.SelectAccount.Candidates)
	}
}

func TestConvertErrors(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		kind string
	}{
		{"no_userid", `{"status":1,"error_code":0,"data":{"token":"t"}}`, apierr.KindAuthentication},
		{"business", `{"status":0,"error_code":35005,"data":{}}`, apierr.KindBusiness},
		{"null_data", `{"status":1,"error_code":0,"data":null}`, apierr.KindDecode},
		{"malformed", `{`, apierr.KindDecode},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw), "unused")
			if err == nil {
				t.Fatal("expected error")
			}
			e, ok := err.(*apierr.ApiError)
			if !ok || e.Kind != tc.kind {
				t.Fatalf("kind=%v want %s", err, tc.kind)
			}
		})
	}
}
