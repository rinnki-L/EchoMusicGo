package login

import (
	"strings"
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":7,"token":"tok","t1":"refresh","t_expire_time":1700000000,"nickname":"昵称","pic":"http://a"}}`)
	got, err := Convert(raw, "seed")
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 7 || got.Token != "tok" || got.Nickname != "昵称" || got.AvatarURL != "http://a" {
		t.Fatalf("授权字段不符: %+v", got)
	}
	if got.RefreshCredential == nil || *got.RefreshCredential != "refresh" {
		t.Fatalf("refresh 不符: %+v", got.RefreshCredential)
	}
	if got.ExpiresAtSeconds == nil || *got.ExpiresAtSeconds != 1700000000 {
		t.Fatalf("过期时间不符: %+v", got.ExpiresAtSeconds)
	}
}

func TestConvertBusinessMessage(t *testing.T) {
	raw := []byte(`{"status":0,"error_code":34173,"data":{"x":1},"error":"  ","message":"  密码错误  ","msg":"fallback"}`)
	_, err := Convert(raw, "seed")
	if err == nil {
		t.Fatal("期望错误")
	}
	ae := err.(*apierr.ApiError)
	if ae.Kind != apierr.KindBusiness || ae.Message != "密码错误" {
		t.Fatalf("错误文案不符: %+v", ae)
	}
}

func TestConvertBusinessMessageFallsThrough(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"object skipped", `{"status":0,"error_code":1,"data":{"a":1},"msg":"  提示  "}`, "提示"},
		{"too long skipped", `{"status":0,"error_code":1,"msg":"` + strings.Repeat("x", 1025) + `"}`, "请求失败"},
		{"none", `{"status":0,"error_code":1}`, "请求失败"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw), "seed")
			if err == nil || err.(*apierr.ApiError).Message != tc.want {
				t.Fatalf("message=%v want %q", err, tc.want)
			}
		})
	}
}

func TestConvertErrors(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		kind string
	}{
		{"malformed", `{`, apierr.KindDecode},
		{"missing status", `{"error_code":0}`, apierr.KindDecode},
		{"bad status", `{"status":"x","error_code":0}`, apierr.KindDecode},
		{"null data", `{"status":1,"error_code":0,"data":null}`, apierr.KindDecode},
		{"zero user", `{"status":1,"error_code":0,"data":{"userid":0,"token":"t"}}`, apierr.KindAuthentication},
		{"empty token", `{"status":1,"error_code":0,"data":{"userid":7}}`, apierr.KindAuthentication},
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

func TestConvertDoesNotLeakSeed(t *testing.T) {
	tokenValue := "secret-" + "value-12345"
	raw := []byte(`{"status":0,"error_code":1,"data":{"credential":"` + tokenValue + `"}}`)
	_, err := Convert(raw, "seed-material")
	if err == nil {
		t.Fatal("期望错误")
	}
	if strings.Contains(err.Error(), "seed-material") || strings.Contains(err.Error(), tokenValue) {
		t.Fatalf("错误泄露敏感材料: %v", err)
	}
}
