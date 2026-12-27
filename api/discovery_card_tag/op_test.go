package discovery_card_tag

import (
	"context"
	"testing"

	"probe/api"
	"probe/api/discoverycards"
	"probe/apiutil"
)

type fakeDC struct {
	raw []byte
	eps []apiutil.Endpoint
}

func (f *fakeDC) RequestEndpoint(_ context.Context, _ apiutil.Identity, _ apiutil.Endpoint) ([]byte, error) {
	return nil, nil
}

func (f *fakeDC) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	return f.raw, nil
}

func TestHandlerForcesTagCard(t *testing.T) {
	entry, ok := api.Lookup(api.OpDiscoveryCardTag)
	if !ok {
		t.Fatal("discovery_card_tag 未注册")
	}
	q := entry.NewQuery().(*discoverycards.Query)
	q.CardID = 9999 // 被固定 3103 覆盖
	c := &fakeDC{raw: []byte(`{"status":1,"error_code":0,"data":{"song_list":[{"mixsongid":"1","songname":"A"}]}}`)}
	if _, err := entry.Handler(context.Background(), c, apiutil.Identity{}, q); err != nil {
		t.Fatal(err)
	}
	// tag 路由固定 3103 且 detail=false → 走 tag 预览端点（tag_card_recommend，无 card_id）。
	if _, ok := c.eps[0].Params["card_id"]; ok {
		t.Fatalf("tag preview must not carry card_id: %v", c.eps[0].Params)
	}
	if c.eps[0].Path != "/youth/v1/song/tag_card_recommend" {
		t.Fatalf("path: %s", c.eps[0].Path)
	}
}
