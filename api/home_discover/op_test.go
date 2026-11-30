package home_discover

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

func TestExecuteEndpointAndDefaultPageSize(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"items":[]}}`)}
	id := apiutil.Identity{UserID: 66}
	if _, err := Execute(context.Background(), c, id, Query{}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/homediscoverrec/v1/client/home_discover_rec" ||
		ep.Method != "POST" || ep.Router != "" {
		t.Fatalf("endpoint=%+v", ep)
	}
	wantParams := map[string]string{
		"module_key": "home_discover_rec", "module_id": "1", "area_code": "1",
		"platform": "android", "userid": "66", "clientver": "20809",
	}
	for key, value := range wantParams {
		if ep.Params[key] != value {
			t.Errorf("params[%s]=%q，期望 %q", key, ep.Params[key], value)
		}
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["support"] != "only_song" || body["recall_type"] != "song" ||
		body["pagesize"] != float64(4) || body["userid"] != float64(66) {
		t.Fatalf("body=%v", body)
	}
	extra, ok := body["go_ky_extra"].([]any)
	if !ok || len(extra) != 3 {
		t.Fatalf("go_ky_extra=%v", body["go_ky_extra"])
	}
}

func TestExecuteCustomPageSize(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{PageSize: 9}); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(c.endpoints[0].Body, &body)
	if body["pagesize"] != float64(9) {
		t.Fatalf("pagesize=%v", body["pagesize"])
	}
}
