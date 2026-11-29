package user_vip_detail

import (
	"context"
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
	got, err := Execute(context.Background(), m, testIdentity(), Query{})
	if err != nil {
		t.Fatalf("Execute 失败: %v", err)
	}
	if len(got.Products) != 2 {
		t.Errorf("products=%d", len(got.Products))
	}
	if m.calls != 1 {
		t.Errorf("calls=%d, want 1", m.calls)
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginVip {
		t.Errorf("Origin=%q, want vip", ep.Origin)
	}
	if ep.Path != "/v1/get_union_vip" {
		t.Errorf("Path=%q", ep.Path)
	}
	if ep.Router != "" {
		t.Errorf("Router should be empty, got %q", ep.Router)
	}
	if ep.Method != http.MethodGet {
		t.Errorf("Method=%q, want GET", ep.Method)
	}
	if ep.Params["busi_type"] != "concept" || len(ep.Params) != 1 {
		t.Errorf("Params=%v", ep.Params)
	}
	if len(ep.Body) != 0 {
		t.Errorf("Body should be empty, got %q", ep.Body)
	}
}

func TestExecuteRequiresLogin(t *testing.T) {
	for _, id := range []apiutil.Identity{
		{Token: "tok", MID: "m", DFID: "d"},
		{UserID: 1, MID: "m", DFID: "d"},
	} {
		m := &mockClient{raw: []byte(successEnvelope)}
		_, err := Execute(context.Background(), m, id, Query{})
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
	_, err := Execute(context.Background(), m, testIdentity(), Query{})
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
