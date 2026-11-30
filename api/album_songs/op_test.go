package album_songs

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
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"songs":[]}}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 42})
	if err != nil {
		t.Fatal(err)
	}
	if got.Page.Page == nil || *got.Page.Page != 1 ||
		got.Page.PageSize == nil || *got.Page.PageSize != 30 {
		t.Fatalf("默认分页=%+v", got.Page)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/album_audio/lite" ||
		ep.Router != "openapi.kugou.com" || ep.Method != "POST" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Headers["kg-tid"] != "255" {
		t.Fatalf("headers=%+v", ep.Headers)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body 不是合法 JSON: %v", err)
	}
	if body["album_id"] != "42" || body["is_buy"] != "" || body["page"] != float64(1) || body["pagesize"] != float64(30) {
		t.Fatalf("body=%v", body)
	}
}

func TestExecuteRejectsInvalidInputWithoutRequest(t *testing.T) {
	c := &fakeClient{}
	cases := []Query{
		{ID: 0},
		{ID: 1, PageSize: 101},
	}
	for _, q := range cases {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Errorf("Query=%+v 应报输入错误", q)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求，实际 %d 次", len(c.endpoints))
	}
}
