package comment_count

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

func TestConvert(t *testing.T) {
	n, err := Convert([]byte(`{"abc123":42}`), "abc123")
	if err != nil || n == nil || *n != 42 {
		t.Fatalf("convert: %v %v", n, err)
	}
	if n, _ := Convert([]byte(`{}`), "x"); n != nil {
		t.Fatal("missing should be nil")
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"h":1}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Hash: "h"}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginSumComment || ep.Router != "sum.comment.service.kugou.com" ||
		ep.Params["r"] != "comments/getcommentsnum" {
		t.Fatalf("endpoint mismatch: %+v", ep)
	}
}
