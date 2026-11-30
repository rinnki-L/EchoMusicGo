package discovery_card_tag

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

func (f *fakeClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestExecuteForcesTagCard(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{
		"tag_list":[
			{"label_id":1,"label_name":"流行","song_list":[{"mixsongid":"1","songname":"A","audio_info":{"hash":"H1"}}]},
			{"label_id":2,"label_name":"摇滚","song_list":[{"mixsongid":"2","songname":"B","audio_info":{"hash":"H2"}}]}
		],"song_list":[]}}`)
	c := &fakeClient{raw: raw}
	card, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{CardID: 9999, Detail: true, TagID: "9"})
	if err != nil {
		t.Fatal(err)
	}
	if card.ID != 3103 {
		t.Fatalf("id=%d，期望固定 3103", card.ID)
	}
	if card.Description != "流行 · 摇滚" || len(card.Groups) != 2 {
		t.Fatalf("card=%+v", card)
	}
	ep := c.endpoints[0]
	if ep.Path != "/youth/v1/song/tag_card_recommend" {
		t.Fatalf("detail 应被强制 false 并走 tag_card: %q", ep.Path)
	}
	if _, ok := ep.Params["card_id"]; ok {
		t.Fatalf("tag 模式不应带 card_id: %v", ep.Params)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["tagid"] != "9" {
		t.Fatalf("body=%v", body)
	}
}

func TestExecutePropagatesBusinessError(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":3}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{}); err == nil {
		t.Fatal("业务失败应透传")
	}
}
