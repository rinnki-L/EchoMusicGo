package captcha_sent

import (
	"testing"

	"probe/apierr"
)

func TestConvert(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		kind string
	}{
		{"success", `{"status":1,"error_code":0}`, ""},
		{"numeric_string", `{"status":"1","error_code":"0"}`, ""},
		{"business", `{"status":0,"error_code":35005}`, apierr.KindBusiness},
		{"login_expired", `{"status":0,"error_code":20018}`, apierr.KindBusiness},
		{"null", `null`, apierr.KindDecode},
		{"malformed", `{`, apierr.KindDecode},
		{"missing_code", `{"status":1}`, apierr.KindDecode},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert([]byte(tc.raw))
			if tc.kind != "" {
				if err == nil {
					t.Fatal("expected error")
				}
				e, ok := err.(*apierr.ApiError)
				if !ok || e.Kind != tc.kind {
					t.Fatalf("kind=%v want %s", err, tc.kind)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !got.Sent {
				t.Error("Sent=false")
			}
		})
	}
}
