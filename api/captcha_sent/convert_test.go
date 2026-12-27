package captcha_sent

import (
	"testing"

	"probe/apierr"
)

func TestConvert(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		sent bool
		kind string
	}{
		{"success", `{"status":1,"error_code":0}`, true, ""},
		{"business", `{"status":0,"error_code":20010}`, false, apierr.KindBusiness},
		{"malformed", `{`, false, apierr.KindDecode},
		{"missing status", `{"error_code":0}`, false, apierr.KindDecode},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert([]byte(tc.raw))
			if tc.kind == "" {
				if err != nil || !got.Sent {
					t.Fatalf("期望成功，实际 %+v %v", got, err)
				}
				return
			}
			if err == nil || err.(*apierr.ApiError).Kind != tc.kind {
				t.Fatalf("kind=%v want %s", err, tc.kind)
			}
		})
	}
}
