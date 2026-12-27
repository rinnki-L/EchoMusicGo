package effects_match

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

func TestExecuteBuildsMatchRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{}}`)}
	e, err := Execute(context.Background(), c, apiutil.Identity{})
	if err != nil || e != nil {
		t.Fatalf("execute: %v %v (empty common → nil effect)", e, err)
	}
	ep := c.eps[0]
	if ep.Origin != apiutil.OriginEffectsCatalog || ep.Path != "/api/v5/earphone/match" || ep.Method != "GET" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if ep.Params["plat"] != "2" || ep.Params["version"] != "12460" {
		t.Fatalf("params: %v", ep.Params)
	}
}
