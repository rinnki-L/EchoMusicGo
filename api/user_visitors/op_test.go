package user_visitors

import (
	"context"
	"encoding/json"
	"strings"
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
	raw := `{"status":1,"error_code":0,"data":{"total":"10","next":2,"hvisitors":99,"list":[
{"userid":"5","singerid":77,"nickname":"访客","pic":"p","source_desc":"","visit_time":1700000001,"singer_status":1,"vip_type":6,"user_type":17}
]}}`
	page, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if page.Total == nil || *page.Total != 10 || page.NextPage == nil || *page.NextPage != 2 || page.VisitorCount == nil || *page.VisitorCount != 99 {
		t.Fatalf("page=%+v", page)
	}
	u := page.Users[0]
	if u.Key != "user:5" || u.ArtistID == nil || *u.ArtistID != 77 || u.VisitedAtSeconds == nil || *u.VisitedAtSeconds != 1700000001 {
		t.Fatalf("u=%+v", u)
	}
	if !u.Identity.Singer || !u.Membership.SuperActive || !u.Membership.DeluxeActive {
		t.Fatalf("identity/membership=%+v/%+v", u.Identity, u.Membership)
	}
	if u.IdentityFacts.SingerStatus == nil || *u.IdentityFacts.SingerStatus != 1 {
		t.Fatalf("facts=%+v", u.IdentityFacts)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":30001}`)); err == nil || err.Kind != apierr.KindBusiness {
		t.Fatalf("business: %v", err)
	}
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{"list":"x"}}`,
	} {
		if _, err := Convert([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}

func TestExecuteSignsQuery(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{}, 1700000000); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	ep := m.gotEP
	if ep.Path != "/v2/get_visitors" || ep.Router != "usercenter.kugou.com" || m.mode != apiutil.ModeComment {
		t.Fatalf("ep=%+v mode=%+v", ep, m.mode)
	}
	if ep.Params["clientver"] != "10672" || ep.Params["appid"] != "3116" || ep.Params["uuid"] != "-" {
		t.Fatalf("params=%+v", ep.Params)
	}
	if ep.Params["signature"] == "" {
		t.Fatal("缺 signature")
	}
	if ep.Headers["KG-THash"] != "3980f3c" || !strings.Contains(ep.Headers["User-Agent"], "10672") {
		t.Fatalf("headers=%+v", ep.Headers)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body.UserID != 7 || body.TUserID != 7 || body.Page != 1 || body.P == "" {
		t.Fatalf("body=%+v", body)
	}
	if strings.Contains(string(ep.Body), ident().Token) {
		t.Fatal("body 泄露 token")
	}
}

func TestExecuteRequiresLogin(t *testing.T) {
	m := &mockClient{}
	if _, err := Execute(context.Background(), m, apiutil.Identity{Token: "t", MID: "m", DFID: "d"}, Query{}, 1); err == nil {
		t.Fatal("期望未登录")
	} else if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("err=%v", err)
	}
	if m.calls != 0 {
		t.Fatal("不应发请求")
	}
}
