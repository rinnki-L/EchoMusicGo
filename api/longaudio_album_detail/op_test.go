package longaudio_album_detail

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
	raw := []byte(`{"status":1,"error_code":0,"data":[{"album_id":9,"category":2},{"album_id":10}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["9"] != 2 {
		t.Fatalf("convert: %+v", got)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{IDs: []uint64{9, 10}}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/openapi/v2/broadcast" || ep.Headers["KG-TID"] != "78" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{IDs: nil}); err == nil {
		t.Fatal("empty ids should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{IDs: []uint64{0}}); err == nil {
		t.Fatal("zero id should fail")
	}
}
