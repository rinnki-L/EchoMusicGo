package get_verify_info

import (
	"testing"

	"probe/apierr"
)

func TestConvertSMS(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"show":{"msg":"请完成短信验证"},"verify_info":{"a":1},"extinfo":{"b":2},"v_type_list":[32,34],"partnerid_map":{"1":10,"2":-1},"sessionid":"sess-1","txappid":"tx-1","url":"KGCodeTX|https://x","business":8,"v_type":32,"vde":1}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "sms" || got.Vendor != "TX" || got.DisplayMessage != "请完成短信验证" ||
		got.AppID != "tx-1" || got.VerificationType != 32 || len(got.AvailableTypes) != 2 ||
		got.BusinessID == nil || *got.BusinessID != 8 || got.SessionID == nil || *got.SessionID != "sess-1" ||
		got.PartnerStatus["2"] != -1 || got.ProtocolFlag == nil || *got.ProtocolFlag != 1 {
		t.Fatalf("配置不符: %+v", got)
	}
}

func TestConvertProviderRouting(t *testing.T) {
	tests := []struct {
		name     string
		vType    uint32
		url      string
		provider string
		vendor   string
	}{
		{"sms", 32, "", "sms", "UNKNOWN"},
		{"real name", 34, "KGCodeGT|x", "real_name", "GT"},
		{"bind phone", 36, "KGCODEKG|x", "bind_phone", "KG"},
		{"login", 38, "KGCodeKG2|x", "login", "KG2"},
		{"risk", 51, "KGCodeSM|x", "account_risk", "SM"},
		{"tencent fallback", 99, "KGCodeTX|x", "tencent", "TX"},
		{"yd", 1, "KGCodeYD|x", "unsupported", "YD"},
		{"unknown", 1, "OTHER|x", "unsupported", "UNKNOWN"},
		{"no pipe", 1, "KGCodeTX", "unsupported", "UNKNOWN"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(`{"status":1,"error_code":0,"data":{"v_type":` + itoa(tc.vType) + `,"url":"` + tc.url + `"}}`)
			got, err := Convert(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got.Provider != tc.provider || got.Vendor != tc.vendor {
				t.Fatalf("provider=%q vendor=%q，期望 %q/%q", got.Provider, got.Vendor, tc.provider, tc.vendor)
			}
			if got.AvailableTypes == nil {
				t.Error("缺失的 available_types 应归一为空切片")
			}
		})
	}
}

func itoa(v uint32) string {
	if v == 0 {
		return "0"
	}
	var buf [10]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func TestConvertErrors(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		kind string
	}{
		{"malformed", `{`, apierr.KindDecode},
		{"business null data", `{"status":0,"error_code":34173,"data":null}`, apierr.KindBusiness},
		{"null data success", `{"status":1,"error_code":0,"data":null}`, apierr.KindDecode},
		{"missing v_type", `{"status":1,"error_code":0,"data":{}}`, apierr.KindDecode},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw))
			if err == nil || err.(*apierr.ApiError).Kind != tc.kind {
				t.Fatalf("kind=%v want %s", err, tc.kind)
			}
		})
	}
}
