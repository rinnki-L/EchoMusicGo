package login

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

func TestExecuteEndpoint(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":0,"error_code":35005,"data":{}}`)}
	id := apiutil.Identity{UserID: 5, Token: "SECRET", MID: "mid", DFID: "dfid", DeviceName: "Pixel"}
	q := Query{Username: "user", Password: "PWD-SECRET", Code: "1234"}
	_, _ = Execute(context.Background(), m, id, q)
	if !m.called {
		t.Fatal("client not called")
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginGateway || ep.Router != loginHost || ep.Path != "/v9/login_by_pwd" || ep.Method != http.MethodPost {
		t.Errorf("endpoint mismatch: %+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"plat", "support_multi", "clienttime_ms", "t1", "t2", "t3", "dev", "username", "params", "pk"} {
		if _, ok := body[k]; !ok {
			t.Errorf("body missing %q", k)
		}
	}
	if body["username"] != "user" || body["dev"] != "Pixel" {
		t.Errorf("body identity wrong: %+v", body)
	}
	if body["t1"] != T1 || body["t2"] != T2 || body["t3"] != "MCwwLDAsMCwwLDAsMCwwLDA=" {
		t.Errorf("proof constants wrong")
	}
	if strings.Contains(string(ep.Body), "PWD-SECRET") {
		t.Errorf("body leaks raw password")
	}
	if m.gotID.UserID != 0 || m.gotID.Token != "" {
		t.Errorf("identity not anonymous")
	}
}

func TestQueryNoPasswordInString(t *testing.T) {
	q := Query{Username: "user", Password: "PWD-SECRET"}
	if strings.Contains(q.String(), "PWD") || strings.Contains(q.String(), "user") {
		t.Errorf("Query.String leaks sensitive data: %q", q.String())
	}
}

func TestExecuteValidation(t *testing.T) {
	tests := []Query{
		{Username: "", Password: "p"},
		{Username: "  ", Password: "p"},
		{Username: "u", Password: ""},
		{Username: strings.Repeat("u", 257), Password: "p"},
		{Username: "u", Password: strings.Repeat("p", 257)},
		{Username: "u", Password: "p", Code: strings.Repeat("c", 129)},
	}
	id := apiutil.Identity{DeviceName: "dev"}
	for _, q := range tests {
		m := &mockClient{}
		if _, err := Execute(context.Background(), m, id, q); err == nil || m.called {
			t.Errorf("query should fail without request: %q", q.String())
		}
	}
	// 缺设备名也失败。
	m := &mockClient{}
	if _, err := Execute(context.Background(), m, apiutil.Identity{}, Query{Username: "u", Password: "p"}); err == nil || m.called {
		t.Error("missing device name should fail")
	}
}

func TestRegistrationAndErrorText(t *testing.T) {
	e, ok := api.Lookup(opLogin)
	if !ok || e.SnakeName != "login" || e.Upstream != "module/login.rs" {
		t.Fatalf("registration missing: %+v", e)
	}
	m := &mockClient{raw: []byte(`{"status":0,"error_code":20028,"data":"verification needed"}`)}
	_, err := Execute(context.Background(), m, apiutil.Identity{DeviceName: "dev"}, Query{Username: "u", Password: "p"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "PWD") || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("error text leaks credential: %q", err.Error())
	}
}
