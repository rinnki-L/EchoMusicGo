package user_friends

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

func TestConvertArrayRows(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"total":1,"list_ver":5,"lists":[
{"userid":"42","nickname":"好友","pic":"p","source_desc":"","grade":9,"kq_talent":2,"is_star":1,"vip_type":0,"user_type":16,"extra_x":123,"extra_y":{"k":"v"}}
]}}`
	page, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if page.ListRevision == nil || *page.ListRevision != 5 || len(page.Users) != 1 {
		t.Fatalf("page=%+v", page)
	}
	u := page.Users[0]
	if u.Key != "user:42" || u.Following == nil || !*u.Following || u.Mutual == nil || !*u.Mutual {
		t.Fatalf("u=%+v", u)
	}
	if !u.Membership.SuperActive || u.Membership.DeluxeActive {
		t.Fatalf("membership=%+v", u.Membership)
	}
	if u.ProviderExtension == nil || string(u.ProviderExtension) == "{}" {
		t.Fatalf("provider_extension 应保留 extra_* 字段: %s", u.ProviderExtension)
	}
}

func TestConvertEmptyAndUnmapped(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":{"lists":null}}`,
		`{"status":1,"error_code":0,"data":{"lists":[]}}`,
		`{"status":1,"error_code":0,"data":{"lists":{}}}`,
		`{"status":1,"error_code":0,"data":{}}`,
	} {
		page, err := Convert([]byte(raw))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if len(page.Users) != 0 || page.UnmappedEntries != nil {
			t.Fatalf("%s: users=%d unmapped=%s", raw, len(page.Users), page.UnmappedEntries)
		}
	}
	// 非空对象 → unmapped_entries 原样保留。
	page, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"lists":{"a":1}}}`))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if len(page.Users) != 0 || len(page.UnmappedEntries) == 0 {
		t.Fatalf("非空对象应保留 unmapped: %+v", page)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":31700}`)); err == nil || err.Kind != apierr.KindBusiness {
		t.Fatalf("business: %v", err)
	}
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{"lists":[1,2]}}`,
		`{"status":1,"error_code":0,"data":{"lists":[{"nickname":"缺 userid"}]}}`,
	} {
		if _, err := Convert([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}

func TestExecuteMode(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0,"data":{"lists":[]}}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{}, 1700000000); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if m.gotEP.Path != "/v1/friends_list" || m.gotEP.Router != "relationuser.kugou.com" || m.mode != apiutil.ModeComment {
		t.Fatalf("ep=%+v mode=%+v", m.gotEP, m.mode)
	}
}
