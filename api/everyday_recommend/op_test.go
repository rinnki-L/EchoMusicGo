package everyday_recommend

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
	raw := []byte(`{"status":1,"error_code":0,"data":{"song_list":[{"album_audio_id":"12","songname":"歌","timelength":100}],"creation_date":"今天","sub_title":"推荐"}}`)
	got, err := Convert(raw)
	if err != nil || len(got.Songs) != 1 || got.Date != "今天" || got.Songs[0].Title != "歌" {
		t.Fatalf("convert: %+v %v", got, err)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"song_list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/everyday_song_recommend" || ep.Params["platform"] != "ios" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
