package blacklist_list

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
	raw   []byte
}

func (m *mockClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.calls++
	m.gotEP = ep
	return m.raw, nil
}

func ident() apiutil.Identity {
	return apiutil.Identity{UserID: 7, Token: "unit-test-token-plain", MID: "m", DFID: "d"}
}

func TestExecuteSend(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0,"data":{"items":[]}}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{Label: LabelSong, Page: 1, PageSize: 20}, 1700000000); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginRelationUser || ep.Path != "/v2/get_list_items" {
		t.Fatalf("ep=%+v", ep)
	}
	if ep.Headers["KG-TID"] != "473" {
		t.Fatalf("headers=%+v", ep.Headers)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["label"] != "song" || body["source"].(float64) != 3 || body["pagesize"].(float64) != 20 {
		t.Fatalf("body=%+v", body)
	}
	if _, ok := body["p"]; !ok {
		t.Fatal("缺 portrait")
	}
}

func TestExecuteValidation(t *testing.T) {
	cases := []Query{
		{Label: LabelSong, Page: 0, PageSize: 20},
		{Label: LabelSong, Page: 1, PageSize: 0},
		{Label: LabelSong, Page: 1, PageSize: 501},
		{Label: "bogus", Page: 1, PageSize: 20},
	}
	for _, q := range cases {
		m := &mockClient{}
		if _, err := Execute(context.Background(), m, ident(), q, 1); err == nil {
			t.Fatalf("期望 input 错误: %+v", q)
		} else if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%+v: %v", q, err)
		}
		if m.calls != 0 {
			t.Fatalf("%+v: 校验失败不应发请求", q)
		}
	}
}

func TestExecuteRequiresLogin(t *testing.T) {
	m := &mockClient{}
	if _, err := Execute(context.Background(), m, apiutil.Identity{Token: "t", MID: "m", DFID: "d"}, Query{Label: LabelSong, Page: 1, PageSize: 20}, 1); err == nil {
		t.Fatal("期望未登录")
	}
}
