package search_hot

import (
	"context"
	"net/http"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[{"name":"热搜榜","keywords":[{"keyword":"周杰伦","reason":"热","type":3,"icon":1,"jumpurl":"j","json_url":"u"}]}]}}`)
	groups, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Title != "热搜榜" || len(groups[0].Keywords) != 1 {
		t.Fatalf("groups mismatch: %+v", groups)
	}
	k := groups[0].Keywords[0]
	if k.Keyword != "周杰伦" || k.Kind == nil || *k.Kind != 3 || k.JumpURL != "j" {
		t.Fatalf("keyword mismatch: %+v", k)
	}
}

func TestConvertNullAndBusiness(t *testing.T) {
	if g, err := Convert([]byte(`{"status":1,"errcode":0,"data":null}`)); err != nil || len(g) != 0 {
		t.Fatalf("null data should be empty: %v %v", g, err)
	}
	if _, err := Convert([]byte(`{"status":0,"errcode":152,"data":{}}`)); err == nil {
		t.Fatal("business error expected")
	}
}

func TestExecuteEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("calls=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Path != "/api/v3/search/hot_tab" || ep.Router != "msearch.kugou.com" ||
		ep.Method != http.MethodGet || ep.Params["navid"] != "1" || ep.Params["plat"] != "2" {
		t.Fatalf("endpoint mismatch: %+v", ep)
	}
}
