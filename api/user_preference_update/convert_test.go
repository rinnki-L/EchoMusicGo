package user_preference_update

import (
	"testing"

	"probe/apierr"
)

func TestConvertAcknowledgement(t *testing.T) {
	// 实测未改动模式的写入 data 为 ""（user_preference_update.rs:2），仍是成功。
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":""}`,
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":null}`,
	} {
		ack, apiErr := Convert([]byte(raw))
		if apiErr != nil {
			t.Fatalf("%s: %v", raw, apiErr)
		}
		if !ack.Updated {
			t.Fatalf("%s: 应为成功确认", raw)
		}
	}
}

func TestConvertErrors(t *testing.T) {
	// 该端点只走 request::success：20017 也按 business 返回。
	for _, code := range []int64{20017, 30001} {
		_, err := Convert([]byte(`{"status":0,"error_code":` + formatCode(code) + `}`))
		if err == nil || err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != code {
			t.Fatalf("%d 应 business: %v", code, err)
		}
	}
	for _, raw := range []string{`{"status":1}`, `{"status":"x","error_code":0}`, `not json`} {
		if _, err := Convert([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", raw, err)
		}
	}
}

func formatCode(code int64) string {
	if code == 20017 {
		return "20017"
	}
	return "30001"
}
