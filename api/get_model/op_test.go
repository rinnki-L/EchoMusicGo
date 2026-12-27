package get_model

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw []byte
	eps []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	return f.raw, nil
}

func TestExecuteBuildsMarketRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Page: 1, PageSize: 30, Sort: 3}); err != nil {
		t.Fatal(err)
	}
	ep := c.eps[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/ocean/v6/sound/list" || ep.Method != "GET" {
		t.Fatalf("endpoint: %+v", ep)
	}
	want := map[string]string{"super_vip": "1", "sound_ver": "2", "apiver": "3", "classify": "2,3", "plat": "2", "privilege": "1", "page": "1", "pagesize": "30", "sort": "3"}
	for k, v := range want {
		if ep.Params[k] != v {
			t.Fatalf("param %s=%q want %q", k, ep.Params[k], v)
		}
	}
}

func TestExecuteRejectsBadSortAndPaging(t *testing.T) {
	c := &fakeClient{}
	for _, q := range []Query{{1, 20, 1}, {1, 20, 5}, {0, 20, 2}, {1, 51, 2}} {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Fatalf("query %+v should fail", q)
		}
	}
	if len(c.eps) != 0 {
		t.Fatalf("invalid query must not request, got %d", len(c.eps))
	}
}

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"total":1,"data":[{"id":3,"name":"m","singer_privilege":1}]}`)
	page, err := Convert(raw, 1, 30)
	if err != nil || len(page.Items) != 1 || page.Items[0].Source != "market" || page.Items[0].UnavailableReason == nil {
		t.Fatalf("convert: %+v %v", page, err)
	}
}
