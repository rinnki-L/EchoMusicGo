package comment_music_classify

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
	cid := uint64(2364)
	q.CategoryID = &cid
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("calls=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Path != "/mcomment/v1/cmt_classify_list" {
		t.Errorf("path=%q want /mcomment/v1/cmt_classify_list", ep.Path)
	}
	if ep.Method != "POST" {
		t.Errorf("method=%q", ep.Method)
	}
	if ep.Params["pagesize"] != "20" || ep.Params["need_show_image"] != "1" {
		t.Errorf("params mismatch: %+v", ep.Params)
	}
}
