package top_playlist

import (
	"context"
	"encoding/json"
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
	raw := []byte(`{"status":1,"error_code":0,"data":{"special_list":[{"global_collection_id":"g","specialname":"歌单","nickname":"作者","imgurl":"x","specialid":5,"tags":[{"tag_id":1,"tag_name":"流行"}]}]}}`)
	got, err := Convert(raw)
	if err != nil || len(got) != 1 || got[0].Title != "歌单" || len(got[0].Metadata.Tags) != 1 {
		t.Fatalf("convert: %+v %v", got, err)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{CategoryID: "660"}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Router != "specialrec.service.kugou.com" || ep.Path != "/v2/special_recommend" {
		t.Fatalf("endpoint: %+v", ep)
	}
	var body map[string]any
	json.Unmarshal(ep.Body, &body)
	sr := body["special_recommend"].(map[string]any)
	if sr["categoryid"] != "660" || sr["withsong"] != "0" {
		t.Fatalf("body: %s", ep.Body)
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{CategoryID: "abc"}); err == nil {
		t.Fatal("bad category should fail")
	}
}
