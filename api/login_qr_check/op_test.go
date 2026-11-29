package login_qr_check

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"probe/api"
	"probe/apiutil"
	"probe/domain"
)

type mockClient struct {
	called      bool
	gotIdentity apiutil.Identity
	gotEP       apiutil.Endpoint
	raw         []byte
}

func (m *mockClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.called = true
	m.gotIdentity = id
	m.gotEP = ep
	return m.raw, nil
}

func TestExecuteEndpoint(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0,"data":{"status":1}}`)}
	id := apiutil.Identity{UserID: 99, Token: "SECRET", MID: "mid", DFID: "dfid", DeviceName: "Pixel"}
	got, err := Execute(context.Background(), m, id, Query{Key: "KEY-123"})
	if err != nil {
		t.Fatal(err)
	}
	if got.State != domainWaiting() {
		t.Errorf("State=%q", got.State)
	}
	if !m.called {
		t.Fatal("client not called")
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginQrLogin || ep.Path != "/v2/get_userinfo_qrcode" || ep.Method != http.MethodGet {
		t.Errorf("endpoint mismatch: %+v", ep)
	}
	for k, want := range map[string]string{
		"appid": "3116", "srcappid": "2919", "plat": "4",
		"qrcode": "KEY-123", "dev": "Pixel",
	} {
		if ep.Params[k] != want {
			t.Errorf("Params[%q]=%q, want %q", k, ep.Params[k], want)
		}
	}
	if m.gotIdentity.UserID != 0 || m.gotIdentity.Token != "" {
		t.Errorf("identity not anonymous")
	}
}

func domainWaiting() (s domain.QrLoginState) { return domain.QrStateWaiting }

func TestExecuteValidation(t *testing.T) {
	for _, key := range []string{"", "   "} {
		m := &mockClient{}
		if _, err := Execute(context.Background(), m, apiutil.Identity{}, Query{Key: key}); err == nil {
			t.Errorf("empty key %q should fail", key)
		}
		if m.called {
			t.Errorf("empty key %q should not send request", key)
		}
	}
}

func TestRegistrationAndErrorText(t *testing.T) {
	e, ok := api.Lookup(opLoginQrCheck)
	if !ok || e.SnakeName != "login_qr_check" {
		t.Fatalf("registration missing: %+v", e)
	}
	m := &mockClient{raw: []byte(`{"status":0,"error_code":35005,"data":{}}`)}
	_, err := Execute(context.Background(), m, apiutil.Identity{}, Query{Key: "k"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "qrcode=") {
		t.Errorf("error text leaks sensitive data: %q", err.Error())
	}
}
