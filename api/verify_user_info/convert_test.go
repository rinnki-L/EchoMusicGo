package verify_user_info

import (
	"testing"

	"probe/apierr"
)

// TestConvertAcknowledgement 对齐 verify_user_info.rs:47-64 与上游
// contracts.rs:1313-1325 的 sample（invalid-event 也是成功确认）。
func TestConvertAcknowledgement(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantKind string // "" 成功；apierr.KindDecode 或 apierr.KindBusiness
		wantCode int64  // 仅 business 用例有意义
	}{
		{"最小成功", `{"status":1,"error_code":0}`, "", 0},
		// 上游 sample：invalid-event 拿到确认，但它不是登录/授权证明。
		{"上游 invalid-event 样本", `{"status":1,"error_code":0,"data":{"msg":"invalid event"}}`, "", 0},
		{"状态为字符串", `{"status":"1","error_code":"0"}`, "", 0},
		{"错误码缺失默认 0", `{"status":1}`, "", 0},
		{"错误码为 null 等同缺失", `{"status":1,"error_code":null}`, "", 0},
		{"err_code 回退", `{"status":0,"err_code":30791}`, apierr.KindBusiness, 30791},
		{"errcode 回退", `{"status":0,"errcode":30791}`, apierr.KindBusiness, 30791},
		{"error_code 优先于 err_code", `{"status":0,"error_code":1,"err_code":2}`, apierr.KindBusiness, 1},
		{"错误码存在但不可解析不回退", `{"status":0,"error_code":"bad","err_code":2}`, apierr.KindDecode, 0},
		{"status=0 code=0 仍是失败", `{"status":0,"error_code":0}`, apierr.KindBusiness, 0},
		{"status=1 code 非零是失败", `{"status":1,"error_code":30791}`, apierr.KindBusiness, 30791},
		{"未知字段忽略", `{"status":1,"error_code":0,"error_msg":"ok","token":"private"}`, "", 0},
		{"缺 status", `{"error_code":0}`, apierr.KindDecode, 0},
		{"status 为 null", `{"status":null}`, apierr.KindDecode, 0},
		{"status 为布尔", `{"status":true}`, apierr.KindDecode, 0},
		{"status 为对象", `{"status":{}}`, apierr.KindDecode, 0},
		{"status 为小数", `{"status":1.0}`, apierr.KindDecode, 0},
		{"status 字符串非整数", `{"status":"one"}`, apierr.KindDecode, 0},
		{"错误码为布尔", `{"status":0,"error_code":true}`, apierr.KindDecode, 0},
		{"非 JSON", `not-json`, apierr.KindDecode, 0},
		{"非对象", `[]`, apierr.KindDecode, 0},
	}
	for _, tc := range cases {
		got, err := Convert([]byte(tc.raw))
		if tc.wantKind == "" {
			if err != nil {
				t.Fatalf("%s: 意外失败 %+v", tc.name, err)
			}
			if got == nil || !got.Acknowledged {
				t.Fatalf("%s: dto=%+v", tc.name, got)
			}
			continue
		}
		if err == nil {
			t.Fatalf("%s: 期望失败，得到 %+v", tc.name, got)
		}
		if err.Kind != tc.wantKind {
			t.Fatalf("%s: kind=%q，期望 %q（err=%+v）", tc.name, err.Kind, tc.wantKind, err)
		}
		if tc.wantKind == apierr.KindBusiness {
			if err.Code == nil || *err.Code != tc.wantCode {
				t.Fatalf("%s: code=%v，期望 %d", tc.name, err.Code, tc.wantCode)
			}
		}
	}
}
