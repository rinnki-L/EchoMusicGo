package search_lyric

import (
	"context"
	"net/http"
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
	raw := []byte(`{"status":200,"candidates":[{"id":"137","accesskey":"ak","singer":"周","nickname":"n","song":"歌","duration":100,"product_from":"酷狗","language":"国语","krctype":1,"contenttype":0,"score":9}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SourceID != "137" || got[0].WordTimed == nil || !*got[0].WordTimed ||
		got[0].Scrollable == nil || !*got[0].Scrollable {
		t.Fatalf("candidate mismatch: %+v", got)
	}
}

func TestConvertSpecialStatuses(t *testing.T) {
	if g, err := Convert([]byte(`{"status":404,"candidates":[]}`)); err != nil || len(g) != 0 {
		t.Fatalf("404 empty should be empty: %v %v", g, err)
	}
	if _, err := Convert([]byte(`{"status":0,"candidates":[]}`)); err == nil {
		t.Fatal("status!=200 should be business error")
	}
}

func TestExecuteEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":200,"candidates":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Keywords: "周杰伦", DurationMS: 100, AllCandidates: true}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginLyrics || ep.Path != "/v1/search" || ep.Method != http.MethodGet ||
		ep.Params["keyword"] != "周杰伦" || ep.Params["man"] != "yes" || ep.Params["lrctxt"] != "1" {
		t.Fatalf("endpoint mismatch: %+v", ep)
	}
}
