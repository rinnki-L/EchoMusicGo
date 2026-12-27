package captcha_sent

import (
	"context"
	"encoding/json"
	"net/http"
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
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0}`)}
	id := apiutil.Identity{UserID: 9, Token: "tok", T1: "t1", DFID: "dfid", DeviceName: "Pixel", MID: "mid"}
	got, err := Execute(context.Background(), c, id, Query{Mobile: "13800138000"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Sent {
		t.Fatal("sent 应为 true")
	}
	if c.ep.Origin != apiutil.OriginGateway || c.ep.Router != "login.user.kugou.com" ||
		c.ep.Path != "/v7/send_mobile_code" || c.ep.Method != http.MethodPost {
		t.Fatalf("endpoint 不符: %+v", c.ep)
	}
	// 只发设备 MID：清空账号，DFID 固定 "-"。
	if c.id.UserID != 0 || c.id.Token != "" || c.id.T1 != "" || c.id.DFID != "-" || c.id.MID != "mid" {
		t.Fatalf("匿名身份不符: %+v", c.id)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["businessid"] != float64(5) || body["mobile"] != "13800138000" || body["plat"] != float64(3) {
		t.Fatalf("body 不符: %+v", body)
	}
}

func TestExecuteValidation(t *testing.T) {
	for _, mobile := range []string{"", "1380013800", "23800138000", "1380013800x"} {
		c := &fakeClient{}
		_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Mobile: mobile})
		if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
			t.Fatalf("mobile=%q 期望 input，实际 %v", mobile, err)
		}
		if c.called {
			t.Fatal("校验失败不应发请求")
		}
	}
}

func TestRegistration(t *testing.T) {
	entry, ok := api.Lookup(opCaptchaSent)
	if !ok || entry.SnakeName != "captcha_sent" || entry.Upstream != "module/captcha_sent.rs" {
		t.Fatalf("注册项不符: %+v", entry)
	}
}
