package user_follow_add

import (
	"context"
	"encoding/json"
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

func TestConvertSuccess(t *testing.T) {
	c, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"is_friend":1}}`))
	if err != nil || !c.Following || c.Already || c.Mutual == nil || !*c.Mutual {
		t.Fatalf("c=%+v err=%v", c, err)
	}
	c2, err := Convert([]byte(`{"status":1,"error_code":0,"data":{}}`))
	if err != nil || c2.Mutual != nil {
		t.Fatalf("无 is_friend 应 mutual=nil: %+v %v", c2, err)
	}
}

func TestConvertAlreadyFollowed(t *testing.T) {
	c, err := Convert([]byte(`{"status":0,"error_code":31702}`))
	if err != nil || !c.Following || !c.Already || c.Mutual != nil {
		t.Fatalf("c=%+v err=%v", c, err)
	}
}

func TestConvertBusiness(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":30001}`))
	if err == nil || err.Kind != apierr.KindBusiness || *err.Code != 30001 {
		t.Fatalf("err=%v", err)
	}
	if _, err := Convert([]byte(`{"status":1}`)); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("缺 error_code: %v", err)
	}
}

func TestExecuteFollow(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{Target: 88}, 1700000000); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	ep := m.gotEP
	if ep.Path != "/v2/follow" || m.mode != apiutil.ModeComment || ep.Headers["x-router"] != "relation.user.kugou.com" {
		t.Fatalf("ep=%+v mode=%+v", ep, m.mode)
	}
	if ep.Headers["KG-FAKE"] != "7" {
		t.Fatalf("KG-FAKE=%q", ep.Headers["KG-FAKE"])
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["userid"].(float64) != 7 || body["p"] == "" {
		t.Fatalf("body=%+v", body)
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
