package song_exponent_rank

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
	raw := []byte(`{"status":1,"data":{"normal_list":[{"rank_id":1,"rank_name":"榜","highest_rank":2,"rank_times":3,
	  "rank_sort_list":[{"publish_date":"2026-01-01","sort":2,"cid":"c1"}]}],"custom_list":[],"timestamp":123}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Charts) != 1 || got.Charts[0].ID == nil || *got.Charts[0].ID != 1 {
		t.Fatalf("charts: %+v", got.Charts)
	}
	if len(got.Charts[0].History) != 1 || got.Charts[0].History[0].Position == nil || *got.Charts[0].History[0].Position != 2 {
		t.Fatalf("history: %+v", got.Charts[0].History)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}, Query{AlbumAudioID: 9}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/ocean/v6/song/rank_data" || ep.Params["is_get_all"] != "1" || ep.Params["user_id"] != "1" || ep.Params["srcappid"] != "2919" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
