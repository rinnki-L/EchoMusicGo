package login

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
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":34173,"message":"密码错误"}`)}
	id := apiutil.Identity{UserID: 9, Token: "old-token", T1: "old-t1",
		GUID: "guid", MAC: "mac", DeviceName: "Pixel", MID: "mid", DFID: "dfid"}
	_, err := Execute(context.Background(), c, id, Query{Username: "user", Password: "pw", Code: "c1"})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("期望业务错误，实际 %v", err)
	}
	if !c.called {
		t.Fatal("未发起请求")
	}
	if c.ep.Origin != apiutil.OriginGateway || c.ep.Router != loginHost ||
		c.ep.Path != "/v9/login_by_pwd" || c.ep.Method != http.MethodPost {
		t.Fatalf("endpoint 不符: %+v", c.ep)
	}
	// 登录必须匿名：不继承旧账号。
	if c.id.UserID != 0 || c.id.Token != "" || c.id.T1 != "" {
		t.Fatalf("登录未清空账号态: %+v", c.id)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"plat", "support_multi", "clienttime_ms", "t1", "t2", "t3", "dev", "username", "params", "pk"} {
		if _, ok := body[key]; !ok {
			t.Errorf("body 缺 %q", key)
		}
	}
	if body["plat"] != float64(1) || body["support_multi"] != float64(1) ||
		body["t3"] != "MCwwLDAsMCwwLDAsMCwwLDA=" || body["dev"] != "Pixel" {
		t.Fatalf("body 常量不符: %+v", body)
	}
	if body["t1"] != proofT1 || body["t2"] != proofT2 {
		t.Error("t1/t2 不是固定 proof 常量")
	}
	if strings.Contains(string(c.ep.Body), "old-token") || strings.Contains(string(c.ep.Body), "old-t1") {
		t.Error("body 泄露旧账号凭证")
	}
	if strings.Contains(string(c.ep.Body), `"pw"`) {
		t.Error("body 不应包含明文密码（必须走 params 信封）")
	}
}

func TestExecuteValidation(t *testing.T) {
	tests := []struct {
		name string
		q    Query
		id   apiutil.Identity
	}{
		{"empty username", Query{Username: " ", Password: "pw"}, apiutil.Identity{DeviceName: "d"}},
		{"long username", Query{Username: strings.Repeat("a", 257), Password: "pw"}, apiutil.Identity{DeviceName: "d"}},
		{"empty password", Query{Username: "u"}, apiutil.Identity{DeviceName: "d"}},
		{"long password", Query{Username: "u", Password: strings.Repeat("p", 257)}, apiutil.Identity{DeviceName: "d"}},
		{"long code", Query{Username: "u", Password: "p", Code: strings.Repeat("c", 129)}, apiutil.Identity{DeviceName: "d"}},
		{"no device", Query{Username: "u", Password: "p"}, apiutil.Identity{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &fakeClient{}
			_, err := Execute(context.Background(), c, tc.id, tc.q)
			if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
				t.Fatalf("期望 input 错误，实际 %v", err)
			}
			if c.called {
				t.Fatal("校验失败不应发请求")
			}
		})
	}
}

func TestRegistration(t *testing.T) {
	entry, ok := api.Lookup(opLogin)
	if !ok || entry.SnakeName != "login" || entry.Upstream != "module/login.rs" {
		t.Fatalf("注册项不符: %+v", entry)
	}
}
