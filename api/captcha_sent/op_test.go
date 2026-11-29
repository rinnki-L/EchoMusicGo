package captcha_sent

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
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0}`)}
	id := apiutil.Identity{UserID: 9, Token: "SECRET", MID: "mid", DFID: "dfid", DeviceName: "dev"}
	got, err := Execute(context.Background(), m, id, Query{Mobile: "13800138000"})
	if err != nil || !got.Sent {
		t.Fatalf("result=%+v err=%v", got, err)
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginGateway || ep.Router != loginHost || ep.Path != "/v7/send_mobile_code" || ep.Method != http.MethodPost {
		t.Errorf("endpoint mismatch: %+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["businessid"] != float64(5) || body["mobile"] != "13800138000" || body["plat"] != float64(3) {
		t.Errorf("body mismatch: %+v", body)
	}
	// 匿名快照且 dfid="-"。
	if m.gotID.UserID != 0 || m.gotID.Token != "" || m.gotID.DFID != "-" {
		t.Errorf("identity not anonymous/dfid=-: %+v", m.gotID)
	}
}

func TestExecuteValidation(t *testing.T) {
	m := &mockClient{}
	_, err := Execute(context.Background(), m, apiutil.Identity{}, Query{Mobile: "123"})
	if err == nil || m.called {
		t.Errorf("invalid mobile should fail without request")
	}
}

func TestRegistrationAndErrorText(t *testing.T) {
	e, ok := api.Lookup(opCaptchaSent)
	if !ok || e.SnakeName != "captcha_sent" {
		t.Fatalf("registration missing: %+v", e)
	}
	m := &mockClient{raw: []byte(`{"status":0,"error_code":35005}`)}
	_, err := Execute(context.Background(), m, apiutil.Identity{}, Query{Mobile: "13800138000"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "13800138000") {
		t.Errorf("error text leaks mobile: %q", err.Error())
	}
}
