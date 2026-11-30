package artist_albums

import (
	"context"
	"encoding/json"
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
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if *got.Page != 1 || *got.PageSize != 30 {
		t.Fatalf("默认分页=%+v", got)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/kmr/v1/author/albums" ||
		ep.Router != "openapi.kugou.com" || ep.Method != "POST" || ep.Headers["kg-tid"] != "36" {
		t.Fatalf("endpoint=%+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["author_id"] != float64(5) || body["pagesize"] != float64(30) ||
		body["page"] != float64(1) || body["sort"] != float64(3) ||
		body["category"] != float64(1) || body["area_code"] != "all" {
		t.Fatalf("body=%v", body)
	}
}

func TestExecuteSortAndValidation(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 5, Sort: "new"}); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(c.endpoints[0].Body, &body)
	if body["sort"] != float64(1) {
		t.Fatalf("new 排序应为 1: %v", body)
	}

	bad := &fakeClient{}
	for _, q := range []Query{{ID: 0}, {ID: 1, PageSize: 101}, {ID: 1, Sort: "unknown"}} {
		if _, err := Execute(context.Background(), bad, apiutil.Identity{}, q); err == nil {
			t.Errorf("Query=%+v 应报错", q)
		}
	}
	if len(bad.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求")
	}
}
