package user_follow

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type mockClient struct {
	calls int
	gotEP apiutil.Endpoint
	raw   []byte
	err   error
}

func (m *mockClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.calls++
	m.gotEP = ep
	if m.err != nil {
		return nil, m.err
	}
	return m.raw, nil
}

func id() apiutil.Identity {
	return apiutil.Identity{UserID: 900000, Token: "unit-test-token-plain", MID: "mid-1", DFID: "dfid-1"}
}

func TestExecuteRequest(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0,"data":{"lists":[]}}`)}
	got, err := Execute(context.Background(), m, id(), Query{}, 1700000000)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got == nil {
		t.Fatal("nil page")
	}
	if m.calls != 1 {
		t.Fatalf("calls=%d", m.calls)
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v4/follow_list" ||
		ep.Router != "relationuser.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Params["plat"] != "1" {
		t.Fatalf("plat=%q", ep.Params["plat"])
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body.Merge != 2 || body.NeedIdenType != 1 || body.UserID != 900000 ||
		body.ExtParams != "k_pic,jumptype,singerid,score" || body.P == "" {
		t.Fatalf("body=%+v", body)
	}
	if strings.Contains(string(ep.Body), id().Token) {
		t.Fatal("body 泄露明文 token")
	}
}

func TestExecuteRequiresLogin(t *testing.T) {
	for _, ident := range []apiutil.Identity{
		{Token: "t", MID: "m", DFID: "d"},
		{UserID: 1, MID: "m", DFID: "d"},
	} {
		m := &mockClient{}
		if _, err := Execute(context.Background(), m, ident, Query{}, 1); err == nil {
			t.Fatal("期望未登录错误")
		} else if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindAuthentication {
			t.Fatalf("err=%v", err)
		}
		if m.calls != 0 {
			t.Fatalf("校验失败不应发请求")
		}
	}
}

func TestExecuteTransportErrorNoLeak(t *testing.T) {
	m := &mockClient{err: apierr.New(apierr.KindTransport, "网络请求失败")}
	_, err := Execute(context.Background(), m, id(), Query{}, 1)
	if err == nil {
		t.Fatal("期望错误")
	}
	for _, secret := range []string{"unit-test-token-plain", "signature", "http"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("错误泄露 %q: %s", secret, err.Error())
		}
	}
}
