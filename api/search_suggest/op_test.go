package search_suggest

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
	raw := []byte(`{"status":1,"error_code":0,"data":[{"LableName":"歌曲","RecordCount":5,"RecordDatas":[{"HintInfo":"周杰伦","MatchCount":2,"Hot":9,"Use":"hot","subtitle":"歌手","tags":["流行"],"jump":{"type":"song","id":123,"url":"u"}}]}],"SingerShortcut":{"x":1},"Shortcuts":null}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Groups) != 1 || got.Groups[0].Title != "歌曲" || len(got.Groups[0].Items) != 1 {
		t.Fatalf("groups mismatch: %+v", got.Groups)
	}
	it := got.Groups[0].Items[0]
	if it.Text != "周杰伦" || it.Jump == nil || it.Jump.ID == nil || *it.Jump.ID != 123 {
		t.Fatalf("item mismatch: %+v", it)
	}
	if len(got.SingerShortcutExtension) == 0 || len(got.ShortcutsExtension) != 0 {
		t.Fatalf("extension mismatch: %+v", got)
	}
}

func TestExecuteEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Keyword: "周"}); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("calls=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Path != "/v2/getSearchTip" || ep.Router != "searchtip.kugou.com" || ep.Method != http.MethodGet ||
		ep.Params["keyword"] != "周" || ep.Params["AlbumTipCount"] != "10" || ep.Params["radiotip"] != "1" {
		t.Fatalf("endpoint mismatch: %+v", ep)
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeClient{}
	for _, q := range []Query{
		{Keyword: "  "},
		{Keyword: "x", AlbumLimit: 0, CorrectionLimit: 101},
	} {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err == nil {
			t.Fatalf("expected validation error for %+v", q)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("validation should not send requests, got %d", len(c.endpoints))
	}
}
