package effects_artist

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw  []byte
	eps  []apiutil.Endpoint
	used []string
}

func (f *fakeClient) RequestClearDefaults(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	f.used = append(f.used, "clear")
	return f.raw, nil
}

func TestExecuteBuildsArtistRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Page: 2, PageSize: 20}); err != nil {
		t.Fatal(err)
	}
	if len(c.eps) != 1 {
		t.Fatalf("calls=%d", len(c.eps))
	}
	ep := c.eps[0]
	if ep.Origin != apiutil.OriginEffectsCatalog || ep.Path != "/api/v3/sound/list" || ep.Method != "GET" {
		t.Fatalf("endpoint: %+v", ep)
	}
	want := map[string]string{"plat": "2", "version": "12460", "apiver": "2", "sort": "1", "classify": "1", "page": "2", "pagesize": "20"}
	for k, v := range want {
		if ep.Params[k] != v {
			t.Fatalf("param %s=%q want %q (all=%v)", k, ep.Params[k], v, ep.Params)
		}
	}
}

func TestExecuteRejectsBadPagingWithoutRequest(t *testing.T) {
	c := &fakeClient{}
	for _, q := range []Query{{0, 20}, {1, 0}, {1, 51}} {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Fatalf("query %+v should fail", q)
		}
	}
	if len(c.eps) != 0 {
		t.Fatalf("bad paging must not request, got %d", len(c.eps))
	}
}

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"total":1,"data":[{"id":9,"name":"live","sound":"https://a/x.wav"}]}`)
	page, err := Convert(raw, 1, 20)
	if err != nil || len(page.Items) != 1 || page.Items[0].Source != "artist" {
		t.Fatalf("convert: %+v %v", page, err)
	}
}
