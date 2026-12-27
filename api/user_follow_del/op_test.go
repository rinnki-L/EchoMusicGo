package user_follow_del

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

func TestConvert(t *testing.T) {
	c, err := Convert([]byte(`{"status":1,"error_code":0}`))
	if err != nil || c.Following || c.Mutual != nil || c.Already {
		t.Fatalf("c=%+v err=%v", c, err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":30001}`)); err == nil || err.Kind != apierr.KindBusiness {
		t.Fatalf("business: %v", err)
	}
	if _, err := Convert([]byte(`{"error_code":0}`)); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("缺 status: %v", err)
	}
}

func TestExecuteUnfollow(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{Target: 88}, 1); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	ep := m.gotEP
	if ep.Path != "/v1/unfollow" || m.mode != apiutil.ModeComment || ep.Headers["x-router"] != "relationuser.kugou.com" {
		t.Fatalf("ep=%+v mode=%+v", ep, m.mode)
	}
}

func TestExecuteRequiresLogin(t *testing.T) {
	m := &mockClient{}
	if _, err := Execute(context.Background(), m, apiutil.Identity{Token: "t", MID: "m", DFID: "d"}, Query{Target: 1}, 1); err == nil {
		t.Fatal("期望未登录")
	}
	if m.calls != 0 {
		t.Fatal("不应发请求")
	}
}
