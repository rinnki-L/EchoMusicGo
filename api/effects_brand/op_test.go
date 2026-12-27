package effects_brand

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw []byte
	eps []apiutil.Endpoint
}

func (f *fakeClient) RequestClearDefaults(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	return f.raw, nil
}

func TestExecuteBuildsBrandRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Page: 1, PageSize: 50}); err != nil {
		t.Fatal(err)
	}
	ep := c.eps[0]
	if ep.Origin != apiutil.OriginEffectsCatalog || ep.Path != "/api/v5/earphone/get_brand" || ep.Method != "GET" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if ep.Params["sort"] != "1" || ep.Params["page"] != "1" || ep.Params["pagesize"] != "50" {
		t.Fatalf("params: %v", ep.Params)
	}
}

func TestExecuteRejectsBadPaging(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Page: 0, PageSize: 20}); err == nil {
		t.Fatal("page=0 should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Page: 1, PageSize: 51}); err == nil {
		t.Fatal("size=51 should fail")
	}
	if len(c.eps) != 0 {
		t.Fatalf("must not request, got %d", len(c.eps))
	}
}
