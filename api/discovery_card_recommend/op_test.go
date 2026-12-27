package discovery_card_recommend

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

func TestHandlerBatches(t *testing.T) {
	entry, ok := api.Lookup(api.OpDiscoveryCardRecommend)
	if !ok {
		t.Fatal("discovery_card_recommend 未注册")
	}
	q := entry.NewQuery().(*discoverycards.Query)
	q.Cards = []uint32{3001}
	c := &fakeDC{raw: []byte(`{"status":1,"error_code":0,"data":{"responses":[{"module":"y_song_module_1","body":"{}"}]}}`)}
	dto, err := entry.Handler(context.Background(), c, apiutil.Identity{}, q)
	if err != nil {
		t.Fatal(err)
	}
	res, ok := dto.(*discoverycards.RecommendResult)
	if !ok || len(res.Responses) != 1 {
		t.Fatalf("result: %+v", dto)
	}
	if c.eps[0].Path != "/card/v1/pxy/youth_recommend" {
		t.Fatalf("path: %s", c.eps[0].Path)
	}
}
