package youth_audio_cover

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	discovery []apiutil.Endpoint
}

func (f *fakeClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.discovery = append(f.discovery, ep)
	return f.raw, nil
}

func TestConvertAlbumCover(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"album":{"cover":"http://c/1.jpg"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.CoverURL == nil || *got.CoverURL != "http://c/1.jpg" {
		t.Fatalf("cover: %+v", got.CoverURL)
	}
}

func TestConvertAuthorFallback(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"album":{"cover":""},"authors":[{"avatar":""},{"avatar":"http://a/2.jpg"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.CoverURL == nil || *got.CoverURL != "http://a/2.jpg" {
		t.Fatalf("fallback cover: %+v", got.CoverURL)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 32155307}); err != nil {
		t.Fatal(err)
	}
	ep := c.discovery[0]
	if ep.Origin != apiutil.OriginClimax || ep.Headers["KG-THash"] != "20afee4" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if len(ep.Path) == 0 || ep.Path[:21] != "/v3/album_audio/cover?"[:21] {
		t.Fatalf("path: %s", ep.Path)
	}
}
