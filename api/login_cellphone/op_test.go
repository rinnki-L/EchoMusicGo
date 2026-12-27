package login_cellphone

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	called bool
	id     apiutil.Identity
	ep     apiutil.Endpoint
	raw    []byte
	err    error
}

func (c *fakeClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.called = true
	c.id = id
	c.ep = ep
	return c.raw, c.err
}

func TestExecuteAssembly(t *testing.T) {
	userID := uint64(42)
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":34173,"msg":"验证码错误"}`)}
	id := apiutil.Identity{UserID: 9, Token: "old-token", T1: "old-t1",
		GUID: "guid", MAC: "mac", DeviceName: "Pixel", MID: "mid", DFID: "dfid"}
	_, err := Execute(context.Background(), c, id, Query{Mobile: "13800138000", Code: "123456", UserID: &userID})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("期望业务错误，实际 %v", err)
	}
	if c.ep.Origin != apiutil.OriginLoginRetry || c.ep.Path != "/v7/login_by_verifycode" ||
		c.ep.Method != http.MethodPost || c.ep.Router != "" {
		t.Fatalf("endpoint 不符: %+v", c.ep)
	}
	if c.ep.Headers["support-calm"] != "1" ||
		c.ep.Headers["User-Agent"] != "Android16-1070-11440-130-0-LOGIN-wifi" {
		t.Fatalf("headers 不符: %+v", c.ep.Headers)
	}
	if c.id.UserID != 0 || c.id.Token != "" || c.id.T1 != "" || c.id.DFID != "dfid" {
		t.Fatalf("匿名身份不符: %+v", c.id)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["plat"] != float64(1) || body["support_multi"] != float64(1) ||
		body["mobile"] != "13*****0" || body["dev"] != "Pixel" || body["gitversion"] != "5f0b7c4" {
		t.Fatalf("body 常量不符: %+v", body)
	}
	if body["userid"] != float64(42) {
		t.Fatalf("userid 未带上: %v", body["userid"])
	}
	if body["key"] == "" || body["t1"] == "" || body["t2"] == "" || body["params"] == "" || body["pk"] == "" {
		t.Fatalf("协议字段缺失: %+v", body)
	}
	if strings.Contains(string(c.ep.Body), "13800138000") || strings.Contains(string(c.ep.Body), "123456") {
		t.Error("body 不应包含完整手机号或验证码")
	}
}

func TestExecuteWithoutUserID(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":34173}`)}
	_, _ = Execute(context.Background(), c, apiutil.Identity{GUID: "g", MAC: "m", DeviceName: "d"}, Query{Mobile: "13800138000", Code: "1"})
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["userid"]; ok {
		t.Fatal("未指定账号时不应带 userid")
	}
}

func TestExecuteValidation(t *testing.T) {
	tests := []struct {
		name string
		q    Query
	}{
		{"short mobile", Query{Mobile: "1380013800", Code: "1"}},
		{"non-digit", Query{Mobile: "1380013800a", Code: "1"}},
		{"empty code", Query{Mobile: "13800138000", Code: "  "}},
		{"long code", Query{Mobile: "13800138000", Code: strings.Repeat("1", 33)}},
	}
	zero := uint64(0)
	tests = append(tests, struct {
		name string
		q    Query
	}{"zero user", Query{Mobile: "13800138000", Code: "1", UserID: &zero}})
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &fakeClient{}
			_, err := Execute(context.Background(), c, apiutil.Identity{GUID: "g", MAC: "m", DeviceName: "d"}, tc.q)
			if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
				t.Fatalf("期望 input，实际 %v", err)
			}
			if c.called {
				t.Fatal("校验失败不应发请求")
			}
		})
	}
}

func TestRegistration(t *testing.T) {
	entry, ok := api.Lookup(opLoginCellphone)
	if !ok || entry.SnakeName != "login_cellphone" || entry.Upstream != "module/login_cellphone.rs" {
		t.Fatalf("注册项不符: %+v", entry)
	}
}
