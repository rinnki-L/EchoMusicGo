package login_token

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/api"
	"probe/apiutil"
)

type mockClient struct {
	called bool
	gotID  apiutil.Identity
	gotEP  apiutil.Endpoint
	raw    []byte
}

func (m *mockClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.called = true
	m.gotID = id
	m.gotEP = ep
	return m.raw, nil
}

func fullIdentity() apiutil.Identity {
	return apiutil.Identity{UserID: 900000, Token: "SECRET-TOKEN", T1: "T1-VALUE",
		GUID: "guid", MAC: "mac", DeviceName: "Pixel", MID: "mid", DFID: "dfid"}
}

func TestExecuteEndpoint(t *testing.T) {
	// 返回一个会让 Convert 失败的响应；我们只断言请求装配。
	m := &mockClient{raw: []byte(`{"status":0,"error_code":35005,"data":{}}`)}
	_, _ = Execute(context.Background(), m, fullIdentity())
	if !m.called {
		t.Fatal("client not called")
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginGateway {
		t.Errorf("Origin=%q", ep.Origin)
	}
	if ep.Path != "/v5/login_by_token" {
		t.Errorf("Path=%q", ep.Path)
	}
	if ep.Router != loginHost {
		t.Errorf("Router=%q", ep.Router)
	}
	if ep.Method != http.MethodPost {
		t.Errorf("Method=%q", ep.Method)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body not JSON: %v", err)
	}
	for _, k := range []string{"dfid", "p3", "plat", "t1", "t2", "t3", "pk", "params", "userid", "clienttime_ms", "dev"} {
		if _, ok := body[k]; !ok {
			t.Errorf("body missing %q", k)
		}
	}
	if body["plat"] != float64(1) || body["t3"] != "MCwwLDAsMCwwLDAsMCwwLDA=" {
		t.Errorf("body constants wrong: plat=%v t3=%v", body["plat"], body["t3"])
	}
	if body["userid"] != float64(900000) || body["dev"] != "Pixel" || body["dfid"] != "dfid" {
		t.Errorf("body identity wrong: %+v", body)
	}
	if strings.Contains(string(ep.Body), "SECRET-TOKEN") {
		t.Errorf("body leaks raw token")
	}
}

func TestExecuteValidation(t *testing.T) {
	m := &mockClient{}
	_, err := Execute(context.Background(), m, apiutil.Identity{UserID: 1})
	if err == nil || m.called {
		t.Errorf("incomplete identity should fail without request")
	}
}

func TestRegistration(t *testing.T) {
	e, ok := api.Lookup(opLoginToken)
	if !ok || e.SnakeName != "login_token" || e.Upstream != "module/login_token.rs" {
		t.Fatalf("registration missing: %+v", e)
	}
}
