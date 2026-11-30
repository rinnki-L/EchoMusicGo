package ai_recommend_song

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

func TestExecuteDefaultsAndBody(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/concepts/v1/ai/recommend_song" ||
		ep.Method != "POST" || ep.Router != "" {
		t.Fatalf("endpoint=%+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["apiver"] != float64(2) || body["source"] != float64(2) ||
		body["pagesize"] != float64(30) || body["page"] != float64(1) {
		t.Fatalf("body=%v", body)
	}
}

func TestExecuteCustomValues(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Page: 3, PageSize: 9, Source: 5}); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(c.endpoints[0].Body, &body)
	if body["page"] != float64(3) || body["pagesize"] != float64(9) || body["source"] != float64(5) {
		t.Fatalf("body=%v", body)
	}
}
