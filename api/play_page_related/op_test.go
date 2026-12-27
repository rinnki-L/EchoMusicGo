package play_page_related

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

func TestConvertMatch(t *testing.T) {
	raw := []byte(`{"status":1,"data":{
	  "realtime":{"count_result":[{"mixsongid":9,"count":100}]},"realtime_show":1,
	  "song_memory":{"song_info":{"mixsongid":9},"first_listen":{"date":"2020","text":"第一次"},"accumulate_play":{"total":5,"duration":300}},
	  "singer_memory":{"singer_info":{"singer_id":3,"name":"歌手","avatar":"http://a/{size}.jpg"},"listen_total":7}}}`)
	got, err := Convert(raw, 9, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got.Listeners == nil || *got.Listeners != 100 || got.FirstListen != "2020" || got.Plays == nil || *got.Plays != 5 {
		t.Fatalf("related: %+v", got)
	}
	if got.Artist != "歌手" || got.ArtistID == nil || *got.ArtistID != "3" || got.Avatar != "http://a/240.jpg" {
		t.Fatalf("artist: %+v", got)
	}
}

func TestConvertMismatchDrops(t *testing.T) {
	raw := []byte(`{"status":1,"data":{"song_memory":{"song_info":{"mixsongid":1}},"singer_memory":{"singer_info":{"singer_id":2}}}}`)
	got, err := Convert(raw, 9, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got.FirstListen != "" || got.Artist != "" || got.ArtistID != nil {
		t.Fatalf("mismatch should drop: %+v", got)
	}
}

func TestExecuteAuth(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{SongID: 9}); err == nil {
		t.Fatal("anonymous should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}, Query{}); err == nil {
		t.Fatal("no song/artist should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}, Query{SongID: 9}); err != nil {
		t.Fatal(err)
	}
}
