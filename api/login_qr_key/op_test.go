package login_qr_key

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"probe/api"
	"probe/apiutil"
)

type mockClient struct {
	gotIdentity apiutil.Identity
	gotEP       apiutil.Endpoint
	raw         []byte
	err         error
	called      bool
}

func (m *mockClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.called = true
	m.gotIdentity = id
	m.gotEP = ep
	return m.raw, m.err
}

const qrsuccess = `{"status":1,"error_code":0,"data":{"qrcode":"K","qrcode_img":"data:image/png;base64,AA=="}}`

func TestExecuteEndpoint(t *testing.T) {
	m := &mockClient{raw: []byte(qrsuccess)}
	id := apiutil.Identity{UserID: 900000, Token: "SECRET-TOKEN", T1: "SECRET-T1", MID: "mid", DFID: "dfid", DeviceName: "dev"}
	got, err := Execute(context.Background(), m, id)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Key != "K" {
		t.Errorf("Key=%q", got.Key)
	}
	if !m.called {
		t.Fatal("client not called")
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginQrLogin {
		t.Errorf("Origin=%q, want qr_login", ep.Origin)
	}
	if ep.Path != "/v2/qrcode" {
		t.Errorf("Path=%q", ep.Path)
	}
	if ep.Method != http.MethodGet {
		t.Errorf("Method=%q", ep.Method)
	}
	for k, want := range map[string]string{
		"appid": "1001", "type": "1", "plat": "4", "srcappid": "2919",
		"qrcode_txt": qrcodeTxt,
	} {
		if ep.Params[k] != want {
			t.Errorf("Params[%q]=%q, want %q", k, ep.Params[k], want)
		}
	}
	// 匿名快照：账号字段被清空。
	if m.gotIdentity.UserID != 0 || m.gotIdentity.Token != "" || m.gotIdentity.T1 != "" {
		t.Errorf("identity not anonymous: %+v", m.gotIdentity)
	}
}

func TestRegistration(t *testing.T) {
	e, ok := api.Lookup(opLoginQrKey)
	if !ok {
		t.Fatal("endpoint not registered")
	}
	if e.SnakeName != "login_qr_key" || e.Upstream != "module/login_qr_key.rs" {
		t.Errorf("registry entry mismatch: %+v", e)
	}
	if _, ok := e.NewQuery().(*Query); !ok {
		t.Errorf("NewQuery type mismatch")
	}
}

func TestErrorTextNoToken(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":0,"error_code":35005,"data":{}}`)}
	_, err := Execute(context.Background(), m, apiutil.Identity{})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "TOKEN") || strings.Contains(err.Error(), "qrcode_txt") || strings.Contains(err.Error(), "https://") {
		t.Errorf("error text leaks sensitive data: %q", err.Error())
	}
}
