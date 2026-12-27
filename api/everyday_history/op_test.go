package everyday_history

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

func TestConvertList(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"lists":[{"date":"20261221","history_name":"opaque","history_title":"昨日推荐"}]}}`)
	got, err := Convert(raw, Query{Mode: ModeList})
	if err != nil || len(got.Days) != 1 {
		t.Fatalf("convert list: %+v %v", got, err)
	}
	if got.Days[0].Date != "20261221" || got.Days[0].HistoryName != "opaque" || got.Days[0].Title != "昨日推荐" {
		t.Fatalf("day: %+v", got.Days[0])
	}
}

func TestConvertSong(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"lists":[{"song_list":[{"album_audio_id":"12","songname":"歌","timelength":100}]}]}}`)
	got, err := Convert(raw, Query{Mode: ModeSong})
	if err != nil || len(got.Songs) != 1 || got.Songs[0].Title != "歌" {
		t.Fatalf("convert song: %+v %v", got, err)
	}
}

func TestConvertBusinessFailure(t *testing.T) {
	raw := []byte(`{"status":0,"error_code":123}`)
	if _, err := Convert(raw, Query{Mode: ModeSong}); err == nil {
		t.Fatal("expected business error")
	}
}

func TestExecuteList(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"lists":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Mode: ModeList}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/everyday/api/v1/get_history" || ep.Router != "everydayrec.service.kugou.com" || ep.Params["mode"] != "list" || ep.Params["platform"] != "ios" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if _, ok := ep.Params["history_name"]; ok {
		t.Fatalf("list mode must not carry history_name: %+v", ep.Params)
	}
}

func TestExecuteSongValidation(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Mode: ModeSong, HistoryName: "", Date: "20261221"}); err == nil {
		t.Fatal("empty history_name should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Mode: ModeSong, HistoryName: "opaque", Date: "2026-12-21"}); err == nil {
		t.Fatal("non-numeric date should fail")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("validation failure must not issue request")
	}
}
