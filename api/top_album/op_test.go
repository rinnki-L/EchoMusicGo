package top_album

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
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{Token: "tok"}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/musicadservice/v1/mobile_newalbum_sp" ||
		ep.Method != "POST" || ep.Router != "" {
		t.Fatalf("endpoint=%+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["apiver"] != float64(20) || body["token"] != "tok" ||
		body["page"] != float64(1) || body["pagesize"] != float64(30) || body["withpriv"] != float64(1) {
		t.Fatalf("body=%v", body)
	}
}
