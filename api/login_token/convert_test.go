package login_token

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"probe/apierr"
)

func responseWith(secu string, fields map[string]any) []byte {
	data := map[string]any{
		"userid": 900000, "t1": "refresh", "t_expire_time": 1700000000,
		"nickname": "nick", "pic": "avatar", "secu_params": secu,
	}
	for k, v := range fields {
		data[k] = v
	}
	b, _ := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": data})
	return b
}

func TestConvertSuccess(t *testing.T) {
	// Convert 接收 Execute 已解密的凭据明文；secu_params 仅需非空（Execute 层才解密）。
	plainCred := []byte(`{"token":"VECTOR-TOKEN-12345"}`)
	raw := responseWith("fixed-nonempty-secu", nil)

	got, err := Convert(raw, plainCred, 900000)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 900000 || got.Token != "VECTOR-TOKEN-12345" || got.RefreshCredential != "refresh" {
		t.Errorf("session mismatch: %+v", got)
	}
	if got.ExpiresAtSeconds == nil || *got.ExpiresAtSeconds != 1700000000 {
		t.Errorf("expiry mismatch: %+v", got.ExpiresAtSeconds)
	}
	if got.Nickname != "nick" || got.AvatarURL != "avatar" {
		t.Errorf("profile mismatch: %+v", got)
	}
}

func TestConvertNumericStringAndMissingExpiry(t *testing.T) {
	raw := []byte(`{"status":"1","error_code":"0","data":{"userid":"5","t1":"r","secu_params":"fixed-secu"}}`)
	got, err := Convert(raw, []byte(`{"token":"T"}`), 5)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 5 || got.ExpiresAtSeconds != nil {
		t.Errorf("mismatch: %+v", got)
	}
}

func TestConvertErrors(t *testing.T) {
	cred := []byte(`{"token":"T"}`)
	tests := []struct {
		name string
		raw  string
		uid  uint64
		kind string
	}{
		{"expired_code", `{"status":0,"error_code":20017,"data":{}}`, 900000, apierr.KindAuthentication},
		{"wrong_user", `{"status":1,"error_code":0,"data":{"userid":900001,"t1":"r","secu_params":"x"}}`, 900000, apierr.KindAuthentication},
		{"zero_user", `{"status":1,"error_code":0,"data":{"userid":0,"t1":"r","secu_params":"x"}}`, 900000, apierr.KindAuthentication},
		{"empty_t1", `{"status":1,"error_code":0,"data":{"userid":900000,"t1":"","secu_params":"x"}}`, 900000, apierr.KindAuthentication},
		{"business_error", `{"status":0,"error_code":35005,"data":{}}`, 900000, apierr.KindBusiness},
		{"null_data", `{"status":1,"error_code":0,"data":null}`, 900000, apierr.KindDecode},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw), cred, tc.uid)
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

func TestConvertErrorTextNoSecret(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":20017,"data":{}}`), []byte(`{"token":"X"}`), 1)
	if err == nil {
		t.Fatal("expected error")
	}
	text := fmt.Sprint(err)
	if text == "" {
		t.Fatal("empty error")
	}
	for _, secret := range []string{"VECTOR-TOKEN-12345", "fixed-seed-for-vector", "SECRET-TOKEN"} {
		if strings.Contains(text, secret) {
			t.Errorf("错误文本泄露凭证 %q: %s", secret, text)
		}
	}
}
