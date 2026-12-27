package artist_memory_listened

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

func TestConvertAndExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":[{"mixsongid":"9","name":"歌","hash":"H"}]}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5, Page: 1, PageSize: 30})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].ID != "9" {
		t.Fatalf("items: %+v", got.Items)
	}
	if c.endpoints[0].Path != "/lstatistics2/v1/singer_memory/listened" || c.endpoints[0].Params["page"] != "1" {
		t.Fatalf("endpoint: %+v", c.endpoints[0])
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5, Page: 0, PageSize: 30}); err == nil {
		t.Fatal("page=0 should fail")
	}
}
