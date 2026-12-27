package comment_rank_topliked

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

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"err_code":0,"data":{"list":[]}}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: "9", Hash: "H", Page: 1, PageSize: 20})
	if err != nil || got == nil {
		t.Fatalf("execute: %v", err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/r/v1/rank/topliked" || ep.Router != "m.comment.service.kugou.com" || ep.Method != "GET" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if ep.Params["schash"] != "H" || ep.Params["extdata"] != "H" || ep.Params["ver"] != "10" || ep.Params["ret_images"] != "1" {
		t.Fatalf("params: %+v", ep.Params)
	}
}

func TestMissingHash(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: "9", Page: 1, PageSize: 20}); err == nil {
		t.Fatal("missing hash should fail")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("should not request")
	}
}
