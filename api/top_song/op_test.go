package top_song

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

func TestExecuteEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 12}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/musicadservice/container/v1/newsong_publish" ||
		ep.Method != "POST" || ep.Router != "" {
		t.Fatalf("endpoint=%+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["rank_id"] != float64(21608) || body["userid"] != float64(12) ||
		body["page"] != float64(1) || body["pagesize"] != float64(30) {
		t.Fatalf("body=%v", body)
	}
	tags, ok := body["tags"].([]any)
	if !ok || len(tags) != 0 {
		t.Fatalf("tags 应为空数组: %v", body["tags"])
	}
}
