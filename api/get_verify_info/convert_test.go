package get_verify_info

import (
	"encoding/json"
	"strings"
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

func TestConvertProviderMapping(t *testing.T) {
	for _, tc := range []struct {
		vtype    uint32
		provider string
	}{
		{32, "sms"}, {34, "real_name"}, {36, "bind_phone"},
		{38, "login"}, {51, "account_risk"},
	} {
		raw := successEnvelope(t, map[string]any{
			"v_type": tc.vtype, "v_type_list": []uint32{tc.vtype},
			"show":          map[string]any{"msg": "unit-message"},
			"partnerid_map": map[string]any{}, "sessionid": "s",
			"txappid": "app", "business": 1, "vde": 0, "url": "",
		})
		got, err := Convert(raw)
		if err != nil {
			t.Fatalf("v_type=%d: %v", tc.vtype, err)
		}
		if got.Provider != tc.provider || got.DisplayMessage != "unit-message" {
			t.Errorf("v_type=%d: provider=%q msg=%q", tc.vtype, got.Provider, got.DisplayMessage)
		}
	}
}

func TestConvertTencentAndVendor(t *testing.T) {
	// 对齐 contracts.rs:1349-1372：url 前缀 KGCodeTX| → provider=tencent, vendor=TX。
	raw := successEnvelope(t, map[string]any{
		"v_type": 23, "url": "KGCodeTX|197787253", "txappid": "197787253",
		"show":        map[string]any{"msg": "密码验证"},
		"v_type_list": []uint32{23}, "partnerid_map": map[string]any{"phone": -1},
		"sessionid": "unit-session", "business": 1000, "vde": 1,
	})
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "tencent" || got.Vendor != "TX" {
		t.Fatalf("provider/vendor=%q/%q", got.Provider, got.Vendor)
	}
	if got.AppID != "197787253" || got.VerificationType != 23 ||
		len(got.AvailableTypes) != 1 || got.AvailableTypes[0] != 23 {
		t.Fatalf("字段不符: %+v", got)
	}
	if got.BusinessID == nil || *got.BusinessID != 1000 {
		t.Fatalf("business_id=%v", got.BusinessID)
	}
	if got.PartnerStatus["phone"] != -1 {
		t.Fatalf("partner_status[phone]=%d", got.PartnerStatus["phone"])
	}
	if got.SessionID == nil || *got.SessionID != "unit-session" {
		t.Fatalf("session_id=%v", got.SessionID)
	}
	if got.ProtocolFlag == nil || *got.ProtocolFlag != 1 {
		t.Fatalf("protocol_flag=%v", got.ProtocolFlag)
	}
}

func TestConvertVendorVariants(t *testing.T) {
	cases := map[string]string{
		"KGCodeTX|x": "TX", "KGCODEGT|x": "GT", "KGCODEKG|x": "KG",
		"KGCODEKG2|x": "KG2", "KGCODESM|x": "SM", "KGCODEYD|x": "YD",
		"UNKNOWN|x": "UNKNOWN", "": "UNKNOWN",
	}
	for url, want := range cases {
		got, err := Convert(successEnvelope(t, map[string]any{"v_type": 24, "url": url}))
		if err != nil {
			t.Fatalf("url=%q: %v", url, err)
		}
		if got.Vendor != want {
			t.Errorf("url=%q vendor=%q want %q", url, got.Vendor, want)
		}
		// KGCodeTX| 前缀覆盖 v_type 映射为 tencent；其余前缀为 unsupported。
		wantProvider := "unsupported"
		if strings.HasPrefix(url, "KGCodeTX|") {
			wantProvider = "tencent"
		}
		if got.Provider != wantProvider {
			t.Errorf("url=%q provider=%q want %q", url, got.Provider, wantProvider)
		}
	}
}

func TestConvertMissingAndErrors(t *testing.T) {
	// 缺 txappid → app_id 空串；缺 business/session/vde → nil。
	got, err := Convert(successEnvelope(t, map[string]any{"v_type": 32}))
	if err != nil {
		t.Fatal(err)
	}
	if got.AppID != "" || got.BusinessID != nil || got.SessionID != nil || got.ProtocolFlag != nil {
		t.Fatalf("缺失字段应零值: %+v", got)
	}
	if got.AvailableTypes == nil || len(got.AvailableTypes) != 0 ||
		got.PartnerStatus == nil || len(got.PartnerStatus) != 0 {
		t.Fatal("v_type_list/partnerid_map 缺失应为空")
	}
	// 数字字符串精确解码：v_type "32" + vde "1"。
	got, err = Convert(successEnvelope(t, map[string]any{"v_type": "32", "vde": "1", "business": "7"}))
	if err != nil || got.Provider != "sms" || got.VerificationType != 32 ||
		got.ProtocolFlag == nil || *got.ProtocolFlag != 1 ||
		got.BusinessID == nil || *got.BusinessID != 7 {
		t.Fatalf("数字字符串解码失败: %+v err=%v", got, err)
	}
	// 越界 vde (uint32) 不能吞成 0。
	if _, err := Convert(successEnvelope(t, map[string]any{"v_type": 32, "vde": 4294967296})); err == nil {
		t.Fatal("越界 vde 应报错")
	}
	// 业务错误码。
	if _, err := Convert([]byte(`{"status":0,"error_code":20028}`)); err == nil ||
		err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != 20028 {
		t.Fatalf("20028 映射失败: %v", err)
	}
	// 坏信封。
	if _, err := Convert([]byte(`{"status":1}`)); err == nil {
		t.Fatal("缺 error_code 应报错")
	}
}
