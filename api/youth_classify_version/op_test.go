package youth_classify_version

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	discovery []apiutil.Endpoint
}

func (f *fakeClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.discovery = append(f.discovery, ep)
	return f.raw, nil
}

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{
	  "total_ver":9,"next_sync_time":60,"is_show_catagory":1,"min_card_count":2,
	  "list":[{"cid":1,"name":"摇滚","sid":5,"count":3,"condition":{"count":3},"list_ver":7,
	    "first_song":{"mixsongid":9,"scid":"s"},"m2":{"x":1}}],
	  "list2":[{"name":"分组","cids":[1],"max_card_count":4}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cards) != 1 || got.Cards[0].Type == nil || *got.Cards[0].Type != 1 || got.Cards[0].ArtistID == nil || *got.Cards[0].ArtistID != "5" {
		t.Fatalf("cards: %+v", got.Cards)
	}
	if got.Visible == nil || !*got.Visible || got.Version == nil || *got.Version != 9 {
		t.Fatalf("meta: %+v", got)
	}
	if len(got.Groups) != 1 || got.Groups[0].Limit == nil || *got.Groups[0].Limit != 4 {
		t.Fatalf("groups: %+v", got.Groups)
	}
}

func TestConvertDowngrade(t *testing.T) {
	_, err := Convert([]byte(`{"status":1,"errcode":0,"data":{"downgrade":1}}`))
	if err == nil {
		t.Fatal("downgrade should error")
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}, Query{Version: 9}); err != nil {
		t.Fatal(err)
	}
	ep := c.discovery[0]
	if ep.Method != "POST" || ep.Headers["KG-THash"] != "1cd1f27" || ep.Params["signature"] == "" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
