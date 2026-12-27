package mv_collect

import (
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	ack, err := Convert([]byte(`{"status":1,"error_code":0}`))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if !ack.Accepted {
		t.Fatal("业务成功应 accepted=true")
	}
}

func TestConvertErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		kind string
	}{
		{"business", `{"status":2,"error_code":35002}`, apierr.KindBusiness},
		{"missing-status", `{"error_code":0}`, apierr.KindDecode},
		{"not-object", `[1]`, apierr.KindDecode},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw))
			apiErr, ok := err.(*apierr.ApiError)
			if !ok || apiErr.Kind != tc.kind {
				t.Fatalf("err=%v，期望 kind=%s", err, tc.kind)
			}
		})
	}
}
