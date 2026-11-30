package favorite_count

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
	got, err := Convert([]byte(`{"status":1,"errcode":0,"data":{"list":[{"mixsongid":1,"count":5,"count_text":"5"}]}}`))
	if err != nil || len(got) != 1 || got[0].Count == nil || *got[0].Count != 5 {
		t.Fatalf("convert: %+v %v", got, err)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{IDs: []uint64{1, 2}}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Params["mixsongids"] != "1,2" {
		t.Fatalf("params: %+v", ep.Params)
	}
}
