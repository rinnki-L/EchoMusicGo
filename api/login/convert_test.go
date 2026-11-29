package login

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"strings"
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
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":42,"token":"unit-token"}}`)
	got, err := Convert(raw, "unused")
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 42 || got.Token != "unit-token" || got.RefreshCredential != nil {
		t.Fatalf("auth mismatch: %+v", got)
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
	if got.UserID != 17 || got.Token != "unit-token" ||
		got.RefreshCredential == nil || *got.RefreshCredential != "unit-refresh" {
		t.Fatalf("auth mismatch: %+v", got)
	}
	if _, err := Convert(raw, "wrong-seed"); err == nil {
		t.Error("wrong seed should fail")
	}
}

func TestConvertFailureMessageFromFields(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"data", `{"status":0,"error_code":12345,"data":"provider explanation","message":"secondary"}`, "provider explanation"},
		{"msg", `{"status":0,"error_code":12345,"data":{"token":"never display"},"msg":"message explanation"}`, "message explanation"},
		{"error", `{"status":0,"error_code":12345,"error":"  error field  "}`, "error field"},
		{"message", `{"status":0,"error_code":12345,"message":"the message"}`, "the message"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw), "unused")
			if err == nil {
				t.Fatal("expected error")
			}
			e, ok := err.(*apierr.ApiError)
			if !ok || e.Kind != apierr.KindBusiness {
				t.Fatalf("kind=%v", err)
			}
			if e.Message != tc.want {
				t.Errorf("message=%q want %q", e.Message, tc.want)
			}
			if e.Code == nil || *e.Code != 12345 {
				t.Errorf("code=%v", e.Code)
			}
		})
	}
}

func TestConvertFailureIgnoresObjectAndLongText(t *testing.T) {
	long := strings.Repeat("x", 1025)
	raw, _ := json.Marshal(map[string]any{"status": 0, "error_code": 12345, "data": long})
	_, err := Convert(raw, "unused")
	e := err.(*apierr.ApiError)
	if e.Message == long {
		t.Error("long text must not be used as message")
	}
	raw2, _ := json.Marshal(map[string]any{"status": 0, "error_code": 12345, "data": map[string]any{"token": "x"}})
	_, err = Convert(raw2, "unused")
	e = err.(*apierr.ApiError)
	if strings.Contains(e.Message, "token") {
		t.Errorf("object data must not be shown: %q", e.Message)
	}
}

func TestConvertChallengeCode(t *testing.T) {
	raw := []byte(`{"status":0,"error_code":20028,"data":"verification needed"}`)
	_, err := Convert(raw, "unused")
	e := err.(*apierr.ApiError)
	if e.Kind != apierr.KindBusiness || e.Code == nil || *e.Code != 20028 {
		t.Fatalf("challenge mapping mismatch: %v", err)
	}
	if e.Message != "verification needed" {
		t.Errorf("message=%q", e.Message)
	}
}

func TestConvertErrors(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		kind string
	}{
		{"no_userid", `{"status":1,"error_code":0,"data":{"token":"t"}}`, apierr.KindAuthentication},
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
