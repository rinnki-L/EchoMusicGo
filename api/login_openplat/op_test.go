package login_openplat

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	providerURL    string
	providerMethod string
	providerResp   *apiutil.ProviderResponse
	providerErr    error
	providerCalls  int

	ep            apiutil.Endpoint
	endpointRaw   []byte
	endpointErr   error
	endpointCalls int
}

func (c *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.endpointCalls++
	c.ep = ep
	return c.endpointRaw, c.endpointErr
}

func (c *fakeClient) ProviderRequest(_ context.Context, method, rawURL string, _ map[string]string) (*apiutil.ProviderResponse, error) {
	c.providerCalls++
	c.providerMethod, c.providerURL = method, rawURL
	return c.providerResp, c.providerErr
}

func TestExecuteAuthorize(t *testing.T) {
	c := &fakeClient{providerResp: &apiutil.ProviderResponse{Bytes: []byte(`{"openid":"oid","access_token":"tok"}`)}}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Stage: StageAuthorize, Code: "code-1"})
	if err != nil {
		t.Fatal(err)
	}
	auth, ok := got.(*loginkit.Authorization)
	if !ok || auth.OpenID != "oid" || auth.AccessToken != "tok" {
		t.Fatalf("authorize 结果不符: %#v", got)
	}
	if c.providerCalls != 1 || c.providerMethod != "POST" ||
		!strings.Contains(c.providerURL, "api.weixin.qq.com/sns/oauth2/access_token") ||
		!strings.Contains(c.providerURL, "code=code-1") {
		t.Fatalf("provider 请求不符: %s %s", c.providerMethod, c.providerURL)
	}
}

func TestExecuteAuthorizeValidation(t *testing.T) {
	c := &fakeClient{}
	_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Stage: StageAuthorize, Code: ""})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("空 code 应 input: %v", err)
	}
	if c.providerCalls != 0 {
		t.Fatal("校验失败不应发起 provider 请求")
	}
}

func TestExecuteFinishAssembly(t *testing.T) {
	c := &fakeClient{endpointRaw: []byte(`{"status":0,"error_code":123}`)}
	id := apiutil.Identity{MID: "m", DFID: "d", GUID: "g", MAC: "x", DeviceName: "dev"}
	_, err := Execute(context.Background(), c, id, Query{Stage: StageFinish, Authorization: loginkit.Authorization{OpenID: "o", AccessToken: "access-1"}})
	if err == nil {
		t.Fatal("期望业务错误（装配已发生）")
	}
	if c.ep.Path != "/v6/login_by_openplat" || c.ep.Router != "login.user.kugou.com" {
		t.Fatalf("endpoint 不符: %+v", c.ep)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["partnerid"] != float64(36) {
		t.Fatalf("partnerid 应为 36: %v", body["partnerid"])
	}
	if _, ok := body["third_appid"]; ok {
		t.Fatal("partner 36 不应附带 third_appid")
	}
}
