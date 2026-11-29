package user_detail

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apiutil"
	"probe/apierr"
)

type mockClient struct {
	gotCtx context.Context
	gotID  apiutil.Identity
	gotEP  apiutil.Endpoint
	calls  int
	raw    []byte
	err    error
}

func (m *mockClient) RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.calls++
	m.gotCtx, m.gotID, m.gotEP = ctx, id, ep
	if m.err != nil {
		return nil, m.err
	}
	return m.raw, nil
}

func testIdentity() apiutil.Identity {
	return apiutil.Identity{UserID: 900000, Token: "unit-test-token-plain", MID: "mid-1", DFID: "dfid-1"}
}

func TestExecuteEndpoint(t *testing.T) {
	m := &mockClient{raw: []byte(successEnvelope)}
	got, err := Execute(context.Background(), m, testIdentity(), Query{}, 1700000000)
	if err != nil {
		t.Fatalf("Execute 失败: %v", err)
	}
	if got.ID != 900000 {
		t.Errorf("ID=%d", got.ID)
	}
	if m.calls != 1 {
		t.Errorf("calls=%d, want 1", m.calls)
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginGateway {
		t.Errorf("Origin=%q, want gateway", ep.Origin)
	}
	if ep.Path != "/v3/get_my_info" {
		t.Errorf("Path=%q", ep.Path)
	}
	if ep.Router != "usercenter.kugou.com" {
		t.Errorf("Router=%q, want usercenter.kugou.com", ep.Router)
	}
	if ep.Method != http.MethodPost {
		t.Errorf("Method=%q, want POST", ep.Method)
	}
	if ep.Params["plat"] != "1" {
		t.Errorf("plat=%q, want 1", ep.Params["plat"])
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body 不是预期 JSON: %v", err)
	}
	if body.VisitTime != 1700000000 || body.UserType != 1 || body.UserID != 900000 {
		t.Errorf("body=%+v", body)
	}
	if body.P == "" {
		t.Error("body.p 不应为空（user_portrait 结果）")
	}
	// body.p 是加密串，不得包含明文 token。
	if strings.Contains(string(ep.Body), testIdentity().Token) {
		t.Error("body 泄露了明文 token")
	}
}

func TestExecuteRequiresLogin(t *testing.T) {
	for _, id := range []apiutil.Identity{
		{Token: "tok", MID: "m", DFID: "d"},        // userid==0
		{UserID: 1, MID: "m", DFID: "d"},           // token 为空
	} {
		m := &mockClient{raw: []byte(successEnvelope)}
		_, err := Execute(context.Background(), m, id, Query{}, 1700000000)
		if err == nil {
			t.Error("期望未登录错误，实际成功")
			continue
		}
		if m.calls != 0 {
			t.Errorf("校验失败时不应发请求，calls=%d", m.calls)
		}
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindAuthentication {
			t.Errorf("err=%v, want authentication", err)
		}
	}
}

func TestExecuteEndpointErrorNoLeak(t *testing.T) {
	m := &mockClient{err: apierr.New(apierr.KindTransport, "网络请求失败")}
	_, err := Execute(context.Background(), m, testIdentity(), Query{}, 1700000000)
	if err == nil {
		t.Fatal("期望传输错误")
	}
	text := err.Error()
	for _, secret := range []string{"unit-test-token-plain", "signature", "http://", "https://"} {
		if strings.Contains(text, secret) {
			t.Errorf("错误文本 %q 泄露了 %q", text, secret)
		}
	}
}
