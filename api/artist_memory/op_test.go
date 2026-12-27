package artist_memory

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
	raw := []byte(`{"status":1,"data":{"listen_total":5,"listen_duration":300,"listen_percent":0.5,
	  "follow_day":7,"song_total":10,"fans_num":2,"milestone":{"first_listen_ts":1,"follow_ts":2},
	  "listened_song_infos":[{"mixsongid":"9","name":"歌","hash":"H","listened":true}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stats.Plays == nil || *got.Stats.Plays != 5 || got.Stats.FollowDays == nil || *got.Stats.FollowDays != 7 {
		t.Fatalf("stats: %+v", got.Stats)
	}
	if len(got.Items) != 1 || got.Items[0].ID != "9" || got.Items[0].Metadata.ArtistListened == nil || !*got.Items[0].Metadata.ArtistListened {
		t.Fatalf("items: %+v", got.Items)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5}); err != nil {
		t.Fatal(err)
	}
	if c.endpoints[0].Path != "/lstatistics2/v1/singer_memory" || c.endpoints[0].Params["page_size"] != "50" {
		t.Fatalf("endpoint: %+v", c.endpoints[0])
	}
}
