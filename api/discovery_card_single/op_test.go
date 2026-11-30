package discovery_card_single

import (
	"context"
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

func TestExecuteUsesSingleCardRoute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"card_info":{"card_title":"T"},"song_list":[]}}`)}
	card, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{CardID: 3001})
	if err != nil {
		t.Fatal(err)
	}
	if card.ID != 3001 || card.Title != "T" {
		t.Fatalf("card=%+v", card)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Path != "/youth/v1/song/single_card_recommend" || ep.Method != "POST" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Params["card_id"] != "3001" || ep.Params["pagesize"] != "30" {
		t.Fatalf("params=%v", ep.Params)
	}
}

func TestExecuteSelectedStyleFeed(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{CardID: 3103, Detail: true}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/youth/v1/song/single_card_recommend" {
		t.Fatalf("detail=true 时应走 single_card: %q", ep.Path)
	}
	if ep.Params["card_id"] != "3103" {
		t.Fatalf("params=%v", ep.Params)
	}
}

func TestExecuteRejectsUnknownCard(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{CardID: 3104}); err == nil {
		t.Fatal("未知卡片应报输入错误")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求")
	}
}
