package top_ip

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

func TestConvertFiltersKind1(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"list":[{"type":1,"title":"歌单","sizable_image_url":"x","extra":{"global_collection_id":"g","specialid":5}},{"type":2,"title":"非歌单","extra":{}}]}}`)
	got, err := Convert(raw)
	if err != nil || len(got) != 1 || got[0].Title != "歌单" || got[0].ID != "g" {
		t.Fatalf("convert: %+v %v", got, err)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/v1/daily_recommend" || ep.Router != "musicadservice.kugou.com" || string(ep.Body) != `{"tags":{}}` {
		t.Fatalf("endpoint: %+v", ep)
	}
}
