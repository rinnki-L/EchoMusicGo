package artist_songs

import (
	"context"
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

func TestExecuteDefaultsAndEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"songs":[]}}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 9})
	if err != nil {
		t.Fatal(err)
	}
	if got.Page == nil || *got.Page != 1 || got.PageSize == nil || *got.PageSize != 100 {
		t.Fatalf("默认分页=%+v", got)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/openapi/kmr/v2/audio_group/author" ||
		ep.Method != "GET" || ep.Router != "" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Headers["kg-tid"] != "36" {
		t.Fatalf("headers=%+v", ep.Headers)
	}
	want := map[string]string{
		"author_id": "9", "area_code": "all", "sort": "2", "page": "1", "pagesize": "100",
		"replace_api_version": "1", "mvdata_need": "1", "show_audio_honor": "1",
		"show_audio_tag": "1", "replace_need": "1",
	}
	for key, value := range want {
		if ep.Params[key] != value {
			t.Errorf("params[%s]=%q，期望 %q", key, ep.Params[key], value)
		}
	}
}

func TestExecuteSortMapping(t *testing.T) {
	for sort, want := range map[string]string{"hot": "1", "new": "2"} {
		c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"songs":[]}}`)}
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 1, Sort: sort}); err != nil {
			t.Fatal(err)
		}
		if c.endpoints[0].Params["sort"] != want {
			t.Errorf("sort=%q 映射为 %q，期望 %q", sort, c.endpoints[0].Params["sort"], want)
		}
	}
}

func TestExecuteRejectsInvalidInput(t *testing.T) {
	c := &fakeClient{}
	for _, q := range []Query{
		{ID: 0},
		{ID: 1, PageSize: 101},
		{ID: 1, Sort: "bad"},
	} {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Errorf("Query=%+v 应报错", q)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求，实际 %d", len(c.endpoints))
	}
}
