package login_qr_check

import (
	"testing"

	"probe/apierr"
	"probe/domain"
)

func TestConvert(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    domain.QrLoginState
		wantUID uint64
		wantErr string
	}{
		{"waiting", `{"status":1,"error_code":0,"data":{"status":1}}`, domain.QrStateWaiting, 0, ""},
		{"expired", `{"status":1,"error_code":0,"data":{"status":0}}`, domain.QrStateExpired, 0, ""},
		{"scanned", `{"status":1,"error_code":0,"data":{"status":2}}`, domain.QrStateScanned, 0, ""},
		{"authorized", `{"status":1,"error_code":0,"data":{"status":4,"userid":900001,"token":"TOK","nickname":"nick","pic":"http://avatar"}}`, domain.QrStateAuthorized, 900001, ""},
		{"authorized_numeric_string", `{"status":"1","error_code":"0","data":{"status":"4","userid":"42","token":"t"}}`, domain.QrStateAuthorized, 42, ""},
		{"authorized_no_token", `{"status":1,"error_code":0,"data":{"status":4,"userid":900001,"token":""}}`, "", 0, apierr.KindAuthentication},
		{"authorized_userid_zero", `{"status":1,"error_code":0,"data":{"status":4,"userid":0,"token":"t"}}`, "", 0, apierr.KindAuthentication},
		{"unknown_status", `{"status":1,"error_code":0,"data":{"status":3}}`, "", 0, apierr.KindBusiness},
		{"business_error", `{"status":0,"error_code":35005,"data":{}}`, "", 0, apierr.KindBusiness},
		{"null_data", `{"status":1,"error_code":0,"data":null}`, "", 0, apierr.KindDecode},
		{"malformed", `{`, "", 0, apierr.KindDecode},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert([]byte(tc.raw))
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("want error %s, got nil", tc.wantErr)
				}
				if e, ok := err.(*apierr.ApiError); !ok || e.Kind != tc.wantErr {
					t.Fatalf("want error %s, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.State != tc.want {
				t.Errorf("State=%q, want %q", got.State, tc.want)
			}
			if tc.wantUID != 0 {
				if got.Authorization == nil || got.Authorization.UserID != tc.wantUID {
					t.Errorf("Authorization userID mismatch: %+v", got.Authorization)
				}
			}
			if tc.want == domain.QrStateAuthorized && got.Authorization == nil {
				t.Error("authorized without authorization")
			}
		})
	}
}

func TestConvertOverflow(t *testing.T) {
	// 越界 userid 不能被吞成 0。
	_, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"status":4,"userid":18446744073709551616,"token":"t"}}`))
	if err == nil {
		t.Fatal("expected overflow error")
	}
}
