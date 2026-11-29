package artist_detail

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
	raw := []byte(`{"status":1,"error_code":0,"data":{"author_id":"1","author_name":"周杰伦","sizable_avatar":"x{size}","long_intro":[{"content":"a"},{"content":"b"}],"fansnums":100,"is_publish":1}}`)
	got, err := Convert(raw)
	if err != nil || got == nil || got.Name != "周杰伦" || got.Description != "a\n\nb" || got.Fans == nil || *got.Fans != 100 {
		t.Fatalf("convert: %+v %v", got, err)
	}
	if got, err := Convert([]byte(`{"status":1,"error_code":0,"data":null}`)); err != nil || got != nil {
		t.Fatal("null should be nil")
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 1}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/kmr/v3/author" || ep.Headers["kg-tid"] != "36" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
