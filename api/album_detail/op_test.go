package album_detail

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
	raw := []byte(`{"status":1,"error_code":0,"data":[{"album_id":"960399","album_name":"专辑","authors":[{"author_id":"1","author_name":"歌手"}],"sizable_cover":"http://x/{size}.jpg","is_publish":"1"}]}`)
	got, err := Convert(raw)
	if err != nil || got == nil || got.Title != "专辑" || len(got.Artists) != 1 || got.Published == nil || !*got.Published {
		t.Fatalf("convert: %+v %v", got, err)
	}
	if got, err := Convert([]byte(`{"status":1,"error_code":0,"data":[{}]}`)); err != nil || got != nil {
		t.Fatal("empty object should be nil")
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 960399}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/kmr/v2/albums" || ep.Router != "openapi.kugou.com" || ep.Headers["kg-tid"] != "255" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
