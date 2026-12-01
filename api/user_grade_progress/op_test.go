package user_grade_progress

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/api/user_grade_info"
	"probe/apiutil"
)

type recordingClient struct {
	called int
	ep     apiutil.Endpoint
	mode   apiutil.RequestMode
	raw    []byte
}

func (c *recordingClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.called++
	c.ep, c.mode = ep, mode
	return c.raw, nil
}

const reportRaw = `{"status":1,"error_code":0,"data":{"userid":42,"p_grade":15,"d_sec":3600}}`

func TestExecuteReportAssembly(t *testing.T) {
	c := &recordingClient{raw: []byte(reportRaw)}
	id := apiutil.Identity{UserID: 42, Token: "secret-token", MID: "m", DFID: "d", UUID: "u"}
	_, err := Execute(context.Background(), c, id, Query{BaselineSeconds: 3600, IncrementSeconds: 60}, 1700000000)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if c.called != 1 || !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("应走 request_grade: %+v", c.mode)
	}
	if c.ep.Path != "/v2/get_grade_info" || c.ep.Router != "userinfo.user.kugou.com" {
		t.Fatalf("Endpoint 不符: %+v", c.ep)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	for key, want := range map[string]any{
		"d_sec": float64(3600), "diff_sec": float64(60), "y_type": float64(0), "m_type": float64(0),
	} {
		if body[key] != want {
			t.Fatalf("上报字段 %s=%v，期望 %v", key, body[key], want)
		}
	}
	if body["key"] != apiutil.GradeKey(1700000000) || body["clienttime"] != float64(1700000000) {
		t.Fatalf("key/时间戳不符: %+v", body)
	}
	if p, _ := body["p"].(string); p == "" {
		t.Fatal("portrait 不应为空")
	}
}

func TestExecuteRequiresLogin(t *testing.T) {
	cases := []struct {
		name string
		id   apiutil.Identity
	}{
		{"no token", apiutil.Identity{UserID: 42, MID: "m", DFID: "d"}},
		{"no user", apiutil.Identity{Token: "secret-token-value", MID: "m", DFID: "d"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordingClient{raw: []byte(reportRaw)}
			_, err := Execute(context.Background(), c, tc.id, Query{}, 1)
			if err == nil || c.called != 0 {
				t.Fatal("未登录应报错且不发请求")
			}
			if strings.Contains(err.Error(), "http") || (tc.id.Token != "" && strings.Contains(err.Error(), tc.id.Token)) {
				t.Fatal("错误文本泄露 URL 或凭证")
			}
		})
	}
}

func TestConvertSharesGradeDTO(t *testing.T) {
	got, err := Convert([]byte(reportRaw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	want, _ := user_grade_info.Convert([]byte(reportRaw))
	if got.UserID == nil || *got.UserID != *want.UserID || got.Grade == nil || *got.Grade != 15 {
		t.Fatalf("应与查询端点共用 DTO: got=%+v want=%+v", got, want)
	}
}
