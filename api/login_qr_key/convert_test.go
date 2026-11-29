package login_qr_key

import (
	"testing"

	"probe/apierr"
	"probe/domain"
)

func TestConvert(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		wantKey    string
		wantPrefix string
		wantKind   string
	}{
		{
			name:       "device_only_success",
			raw:        `{"status":1,"error_code":0,"data":{"qrcode":"KEY-FIXED-0001","qrcode_img":"data:image/png;base64,iVBORw0KGgo="}}`,
			wantKey:    "KEY-FIXED-0001",
			wantPrefix: "data:image/png;base64,",
		},
		{
			name:       "numeric_string_scalars",
			raw:        `{"status":"1","error_code":"0","data":{"qrcode":23456,"qrcode_img":"data:image/png;base64,AA=="}}`,
			wantKey:    "23456",
			wantPrefix: "data:image/png;base64,",
		},
		{
			name:     "business_error",
			raw:      `{"status":0,"error_code":35005,"data":{}}`,
			wantKind: apierr.KindBusiness,
		},
		{
			name:     "null_data",
			raw:      `{"status":1,"error_code":0,"data":null}`,
			wantKind: apierr.KindDecode,
		},
		{
			name:     "malformed",
			raw:      `{"status":1,`,
			wantKind: apierr.KindDecode,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert([]byte(tc.raw))
			if tc.wantKind != "" {
				if err == nil {
					t.Fatalf("expected error kind %s, got nil", tc.wantKind)
				}
				apiErr, ok := err.(*apierr.ApiError)
				if !ok || apiErr.Kind != tc.wantKind {
					t.Fatalf("expected error kind %s, got %v", tc.wantKind, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Key != tc.wantKey {
				t.Errorf("Key=%q, want %q", got.Key, tc.wantKey)
			}
			if len(got.ImageDataURL) < len(tc.wantPrefix) || got.ImageDataURL[:len(tc.wantPrefix)] != tc.wantPrefix {
				t.Errorf("ImageDataURL=%q, want prefix %q", got.ImageDataURL, tc.wantPrefix)
			}
		})
	}
}

func TestConvertDomainType(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"qrcode":"k","qrcode_img":"img"}}`))
	if err != nil {
		t.Fatal(err)
	}
	var _ *domain.QrLoginSession = got
}
