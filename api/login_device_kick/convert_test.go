package login_device_kick

import (
	"testing"

	"probe/apierr"
)

func TestConvertAcknowledgement(t *testing.T) {
	ack, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":""}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if !ack.Removed {
		t.Fatal("成功应返回 removed=true")
	}
}

func TestConvertAuthFailure(t *testing.T) {
	_, apiErr := Convert([]byte(`{"status":0,"error_code":20018}`))
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication ||
		apiErr.Code == nil || *apiErr.Code != 20018 {
		t.Fatalf("20018 应 authentication: %v", apiErr)
	}
}

func TestConvertBusinessFailure(t *testing.T) {
	_, apiErr := Convert([]byte(`{"status":0,"error_code":40001,"msg":"ignored"}`))
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness ||
		apiErr.Code == nil || *apiErr.Code != 40001 {
		t.Fatalf("40001 应 business: %v", apiErr)
	}
}

func TestConvertMalformed(t *testing.T) {
	for _, payload := range []string{
		`not-json`,
		`{}`,
		`{"status":1}`,
		`{"error_code":0}`,
		`{"status":"unknown","error_code":0}`,
		`{"status":1,"error_code":"unknown"}`,
	} {
		if _, apiErr := Convert([]byte(payload)); apiErr == nil ||
			apiErr.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", payload, apiErr)
		}
	}
}
