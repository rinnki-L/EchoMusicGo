package login_qq

import (
	"context"
	"encoding/json"
	"testing"

	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	ep   apiutil.Endpoint
	raw  []byte
	err  error
	call int
}

func (c *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.ep = ep
	return c.raw, c.err
}

func TestExecuteAssembly(t *testing.T) {
	// 让 Convert 在装配后以业务失败收场即可（重点验证请求装配）。
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":123}`)}
	id := apiutil.Identity{UserID: 0, MID: "mid", DFID: "dfid", GUID: "g", MAC: "m", DeviceName: "dev"}
	_, err := Execute(context.Background(), c, id, Query{Authorization: loginkit.Authorization{OpenID: "openid-1", AccessToken: "access-1"}})
	if err == nil {
		t.Fatal("期望业务错误（装配已发生）")
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v6/login_by_openplat" ||
		ep.Router != "login.user.kugou.com" || ep.Method != "POST" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["openid"] != "openid-1" || body["partnerid"] != float64(1) ||
		body["third_appid"] != loginkit.QQLiteAppID || body["t3"] != loginkit.T3 {
		t.Fatalf("body 不符: %v", body)
	}
	if body["t1"] == "" || body["t2"] == "" || body["params"] == "" || body["pk"] == "" {
		t.Fatalf("proof/envelope 缺失: %v", body)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	c := &fakeClient{}
	id := apiutil.Identity{MID: "m", DFID: "d", GUID: "g", MAC: "x", DeviceName: "dev"}
	_, err := Execute(context.Background(), c, id, Query{Authorization: loginkit.Authorization{OpenID: "o"}})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("空 access_token 应 input: %v", err)
	}
	if c.call != 0 {
		t.Fatal("校验失败不应发请求")
	}
}
