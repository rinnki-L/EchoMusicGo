package song_ranking_filter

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
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[{"area":1,"count":5,"name":"内地"}]}}`)
	got, err := Convert(raw)
	if err != nil || len(got.List) != 1 || got.List[0].Name != "内地" {
		t.Fatalf("convert mismatch: %+v %v", got, err)
	}
}

func TestExecutePageParams(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioID: 123, Page: 2, PageSize: 30}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Params["album_audio_id"] != "123" || ep.Params["page"] != "2" || ep.Params["pagesize"] != "30" {
		t.Fatalf("params mismatch: %+v", ep.Params)
	}
}
