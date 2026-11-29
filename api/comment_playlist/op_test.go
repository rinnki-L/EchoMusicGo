package comment_playlist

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

func TestExecuteThinWrapper(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[],"total":0}}`)}
	q := Query{ID: "123", Page: 1, PageSize: 20}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("calls=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Path != "/m.comment.service/v1/cmtlist" {
		t.Errorf("path=%q want /m.comment.service/v1/cmtlist", ep.Path)
	}
	if ep.Method != "POST" {
		t.Errorf("method=%q", ep.Method)
	}
	if ep.Params["pagesize"] != "20" || ep.Params["need_show_image"] != "1" {
		t.Errorf("params mismatch: %+v", ep.Params)
	}
}
