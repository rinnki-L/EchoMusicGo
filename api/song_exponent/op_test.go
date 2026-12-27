package song_exponent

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
	raw := []byte(`{"status":1,"data":{"mixsongid":"9","rank":3,"rank_diff":-1,"exponent":12.5,"exponent_diff":"+2","listener_num":100}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "9" || got.Rank == nil || *got.Rank != 3 || got.IndexChange != "+2" || got.Listeners == nil || *got.Listeners != 100 {
		t.Fatalf("exponent: %+v", got)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{MixSongID: 9}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/count/v1/rank_audio/exponent" || ep.Params["scid"] != "0" || ep.Params["mixsongid"] != "9" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
