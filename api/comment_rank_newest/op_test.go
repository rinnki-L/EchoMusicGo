package comment_rank_newest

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
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: "9", Hash: "H", Page: 1, PageSize: 20}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/r/v1/rank/newest" || ep.Router != "m.comment.service.kugou.com" || ep.Params["schash"] != "H" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
