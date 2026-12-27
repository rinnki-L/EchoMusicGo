package artist_song_hotword_songs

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
	raw := []byte(`{"status":1,"data":{"total":1,"list":[{"album_audio_id":"9","songname":"歌","hash":"H",
	  "author_name":"歌手","album_id":"7","timelength":200000,"filename":"f.mp3",
	  "hash_128":"H128","filesize_128":100,"privilege_128":8}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].ID != "9" || got.Items[0].AlbumID != "7" {
		t.Fatalf("items: %+v", got.Items)
	}
	if len(got.Items[0].Metadata.Resources) != 3 || got.Items[0].Metadata.Resources[0].Quality != "128" {
		t.Fatalf("resources: %+v", got.Items[0].Metadata.Resources)
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5, Word: "", Page: 1, PageSize: 30}); err == nil {
		t.Fatal("empty word should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5, Word: "夏天", Page: 1, PageSize: 0}); err == nil {
		t.Fatal("pagesize=0 should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5, Word: "夏天", Page: 1, PageSize: 500}); err != nil {
		t.Fatal(err)
	}
	if c.endpoints[0].Params["pagesize"] != "100" {
		t.Fatalf("pagesize cap: %+v", c.endpoints[0].Params)
	}
}
