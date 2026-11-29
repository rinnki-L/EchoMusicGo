package login_cellphone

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

func deviceIdentity() apiutil.Identity {
	return apiutil.Identity{UserID: 7, Token: "SECRET", T1: "T1", GUID: "guid", MAC: "mac",
		DeviceName: "Pixel", MID: "mid", DFID: "dfid"}
}

func TestExecuteEndpoint(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":0,"error_code":35005,"data":{}}`)}
	_, _ = Execute(context.Background(), m, deviceIdentity(), Query{Mobile: "13800138000", Code: "123456"})
	if !m.called {
		t.Fatal("client not called")
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginLoginRetry || ep.Path != "/v7/login_by_verifycode" || ep.Method != http.MethodPost {
		t.Errorf("endpoint mismatch: %+v", ep)
	}
	if ep.Headers["support-calm"] != "1" || !strings.Contains(ep.Headers["User-Agent"], "Android16") {
		t.Errorf("headers mismatch: %+v", ep.Headers)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body not JSON: %v", err)
	}
	for _, k := range []string{"plat", "support_multi", "t1", "t2", "clienttime_ms", "mobile", "key", "pk", "params", "dfid", "dev", "gitversion"} {
		if _, ok := body[k]; !ok {
			t.Errorf("body missing %q", k)
		}
	}
	if body["mobile"] != "13*****0" {
		t.Errorf("masked mobile=%v, want 13*****0", body["mobile"])
	}
	if body["gitversion"] != "5f0b7c4" || body["plat"] != float64(1) {
		t.Errorf("body constants wrong: %+v", body)
	}
	if _, ok := body["userid"]; ok {
		t.Errorf("body should not contain userid when not provided")
	}
	if strings.Contains(string(ep.Body), "123456") || strings.Contains(string(ep.Body), "SECRET") {
		t.Errorf("body leaks code/token")
	}
	if m.gotID.UserID != 0 || m.gotID.Token != "" {
		t.Errorf("identity not anonymous")
	}
}

func TestExecuteWithUserID(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":0,"error_code":35005,"data":{}}`)}
	uid := uint64(900000)
	_, _ = Execute(context.Background(), m, deviceIdentity(), Query{Mobile: "13800138000", Code: "1", UserID: &uid})
	var body map[string]any
	_ = json.Unmarshal(m.gotEP.Body, &body)
	if body["userid"] != float64(900000) {
		t.Errorf("body userid=%v", body["userid"])
	}
}

func TestExecuteValidation(t *testing.T) {
	tests := []Query{
		{Mobile: "23800138000", Code: "1"}, // 非 1 开头
		{Mobile: "1380013800", Code: "1"},  // 10 位
		{Mobile: "13800138000", Code: ""},
		{Mobile: "13800138000", Code: strings.Repeat("x", 33)},
	}
	zero := uint64(0)
	tests = append(tests, Query{Mobile: "13800138000", Code: "1", UserID: &zero})
	for _, q := range tests {
		m := &mockClient{}
		if _, err := Execute(context.Background(), m, deviceIdentity(), q); err == nil || m.called {
			t.Errorf("query %+v should fail without request", q)
		}
	}
}

func TestValidMobile(t *testing.T) {
	if !ValidMobile("13800138000") || ValidMobile("23800138000") || ValidMobile("1380013800a") {
		t.Error("ValidMobile mismatch")
	}
}

func TestRegistration(t *testing.T) {
	e, ok := api.Lookup(opLoginCellphone)
	if !ok || e.SnakeName != "login_cellphone" {
		t.Fatalf("registration missing: %+v", e)
	}
}
