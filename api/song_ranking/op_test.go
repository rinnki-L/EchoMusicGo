package song_ranking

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
	raw := []byte(`{"status":1,"errcode":0,"data":{"album_audio_id":123,"title1":"榜","info":[{"platform":1,"ranking_num":5,"platform_name":"酷狗"}]}}`)
	got, err := Convert(raw)
	if err != nil || len(got.Info) != 1 || got.Title1 != "榜" || got.Info[0].RankingNum == nil || *got.Info[0].RankingNum != 5 {
		t.Fatalf("convert mismatch: %+v %v", got, err)
	}
}

func TestExecuteNoPageParams(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioID: 123, Page: 2, PageSize: 30}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Params["album_audio_id"] != "123" {
		t.Fatalf("params mismatch: %+v", ep.Params)
	}
	if _, ok := ep.Params["page"]; ok {
		t.Fatal("page should NOT be in params")
	}
}
