package effects_brand_detail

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

func TestExecuteBuildsBrandDetailRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Page: 1, PageSize: 20, BrandID: 77}); err != nil {
		t.Fatal(err)
	}
	ep := c.eps[0]
	if ep.Origin != apiutil.OriginEffectsCatalog || ep.Path != "/api/v5/earphone/get_model" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if ep.Params["brand_id"] != "77" || ep.Params["page"] != "1" || ep.Params["pagesize"] != "20" {
		t.Fatalf("params: %v", ep.Params)
	}
}

func TestExecuteRejectsZeroBrandAndBadPaging(t *testing.T) {
	c := &fakeClient{}
	for _, q := range []Query{{1, 20, 0}, {0, 20, 77}, {1, 51, 77}} {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Fatalf("query %+v should fail", q)
		}
	}
	if len(c.eps) != 0 {
		t.Fatalf("must not request, got %d", len(c.eps))
	}
}
