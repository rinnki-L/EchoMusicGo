package everyday_more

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
	raw := []byte(`{"status":1,"error_code":0,"data":{"song_list":[{"album_audio_id":"12","songname":"歌","timelength":100}],"song_list_size":30}}`)
	got, err := Convert(raw)
	if err != nil || len(got.Songs) != 1 || got.Songs[0].Title != "歌" {
		t.Fatalf("convert: %+v %v", got, err)
	}
	if got.ReportedCount == nil || *got.ReportedCount != 30 {
		t.Fatalf("reported count: %+v", got.ReportedCount)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"song_list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/everyday/api/v1/more" || ep.Router != "everydayrec.service.kugou.com" || string(ep.Body) != `{"platform":"ios"}` {
		t.Fatalf("endpoint: %+v body=%q", ep, string(ep.Body))
	}
}
