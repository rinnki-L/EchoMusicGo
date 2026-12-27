package user_fans

import (
	"context"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type mockClient struct {
	calls int
	gotEP apiutil.Endpoint
	mode  apiutil.RequestMode
	raw   []byte
}

func (m *mockClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	m.calls++
	m.gotEP, m.mode = ep, mode
	return m.raw, nil
}

func ident() apiutil.Identity {
	return apiutil.Identity{UserID: 7, Token: "unit-test-token-plain", MID: "m", DFID: "d"}
}

func TestExecuteEndpointMode(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0,"data":{"lists":[]}}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{}, 1700000000); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if m.calls != 1 || m.gotEP.Path != "/v2/fans_list" || m.gotEP.Router != "relationuser.kugou.com" {
		t.Fatalf("ep=%+v calls=%d", m.gotEP, m.calls)
	}
	if m.gotEP.Params["dfid"] != "d" {
		t.Fatalf("dfid=%q", m.gotEP.Params["dfid"])
	}
	if m.mode != apiutil.ModeComment {
		t.Fatalf("mode=%+v, want ModeComment(request_grade)", m.mode)
	}
	if len(m.gotEP.Body) == 0 {
		t.Fatal("body 为空")
	}
}

func TestExecuteRequiresLogin(t *testing.T) {
	m := &mockClient{}
	if _, err := Execute(context.Background(), m, apiutil.Identity{Token: "t", MID: "m", DFID: "d"}, Query{}, 1); err == nil {
		t.Fatal("期望未登录错误")
	} else if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("err=%v", err)
	}
	if m.calls != 0 {
		t.Fatal("不应发请求")
	}
}
