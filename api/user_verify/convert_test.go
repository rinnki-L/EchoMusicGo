package user_verify

import (
	"encoding/json"
	"testing"

	"probe/apierr"
)

func successEnvelope(t *testing.T, data any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": data})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestConvertValidAuthorization(t *testing.T) {
	// 对齐 protocol.rs:36-68：valid=0/缺失都 valid=false；auth 为字符串即通过。
	for _, data := range []any{
		map[string]any{"auth": "fixture-only", "valid": 0},
		map[string]any{"auth": "fixture-only"},
		map[string]any{"auth": "fixture-only", "valid": 1},
	} {
		got, err := Convert(successEnvelope(t, data))
		if err != nil {
			t.Fatalf("data=%v: %v", data, err)
		}
		if got.Authorization != "fixture-only" {
			t.Fatalf("authorization=%q", got.Authorization)
		}
		wantValid := false
		if v, ok := data.(map[string]any)["valid"]; ok && v == 1 {
			wantValid = true
		}
		if got.Valid != wantValid {
			t.Fatalf("data=%v valid=%v want %v", data, got.Valid, wantValid)
		}
	}
}

func TestConvertInvalidAuth(t *testing.T) {
	// auth 为 ""/"  "/数字/对象/null 都失败。
	for _, auth := range []any{"", "  ", 123, map[string]any{}, nil} {
		_, err := Convert(successEnvelope(t, map[string]any{"valid": 1, "auth": auth}))
		if err == nil {
			t.Fatalf("auth=%v 期望失败", auth)
		}
		if err.Kind != apierr.KindAuthentication {
			t.Errorf("auth=%v kind=%q want authentication", auth, err.Kind)
		}
	}
}

func TestConvertAuthenticationFailure(t *testing.T) {
	// status==0 && error_code==35005 → authentication 附诊断。
	_, err := Convert([]byte(`{"status":0,"error_code":35005,"data":""}`))
	if err == nil || err.Kind != apierr.KindAuthentication ||
		err.Code == nil || *err.Code != 35005 {
		t.Fatalf("35005 映射失败: %v", err)
	}
	if err.Diagnostics == nil || err.Diagnostics.Phase != "user_authorization_response" {
		t.Fatalf("缺诊断: %+v", err.Diagnostics)
	}
}

func TestConvertOtherBusinessFailure(t *testing.T) {
	// 其他失败覆盖 message，附诊断。
	_, err := Convert([]byte(`{"status":0,"error_code":12345}`))
	if err == nil || err.Kind != apierr.KindBusiness ||
		err.Code == nil || *err.Code != 12345 {
		t.Fatalf("业务码映射失败: %v", err)
	}
	if err.Message != "获取歌曲播放授权失败" {
		t.Fatalf("message=%q", err.Message)
	}
	if err.Diagnostics == nil || err.Diagnostics.Phase != "user_authorization_response" {
		t.Fatalf("缺诊断: %+v", err.Diagnostics)
	}
}

func TestConvertMalformedEnvelope(t *testing.T) {
	if _, err := Convert([]byte(`{"status":1}`)); err == nil {
		t.Fatal("缺 error_code 应报错")
	}
	// data=null → auth 缺失 → authentication 失败（不 panic）。
	if _, err := Convert(successEnvelope(t, nil)); err == nil {
		t.Fatal("data=null 应失败")
	}
}
