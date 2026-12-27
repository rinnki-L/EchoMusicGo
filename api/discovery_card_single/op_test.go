package discovery_card_single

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

func TestHandlerBuildsCard(t *testing.T) {
	entry, ok := api.Lookup(api.OpDiscoveryCardSingle)
	if !ok {
		t.Fatal("discovery_card_single 未注册")
	}
	q := entry.NewQuery().(*discoverycards.Query)
	q.CardID = 3001
	c := &fakeDC{raw: []byte(`{"status":1,"error_code":0,"data":{"song_list":[{"mixsongid":"1","songname":"A"}]}}`)}
	dto, err := entry.Handler(context.Background(), c, apiutil.Identity{}, q)
	if err != nil {
		t.Fatal(err)
	}
	card, ok := dto.(*discoverycards.Card)
	if !ok || len(card.Songs) != 1 || card.Songs[0].Title != "A" {
		t.Fatalf("card: %+v", dto)
	}
	if c.eps[0].Path != "/youth/v1/song/single_card_recommend" {
		t.Fatalf("path: %s", c.eps[0].Path)
	}
}
