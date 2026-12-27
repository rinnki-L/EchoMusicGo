package search

import (
	"testing"

	"probe/apiutil"
	"probe/domain"
)

// 有声书搜索复用 album 端点，category=2（对齐 search.rs:723-733）。
func TestAudiobookBuildEndpoint(t *testing.T) {
	ep, apiErr := buildEndpoint(apiutil.Identity{}, SearchQuery{Keyword: "x", Kind: KindAudiobook, Page: 1, PageSize: 20})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if ep.Path != "/v1/search/album" || ep.Params["category"] != "2" {
		t.Fatalf("endpoint: %+v", ep)
	}
}

func TestAudiobookConvertAlbums(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"page":1,"pagesize":20,"total":1,"lists":[
		{"albumid":5,"albumname":"有声书","singers":[{"id":1,"name":"主播"}],
		 "img":"https://x/{size}.jpg","songcount":11,"publish_time":"2003-07-31"}]}}`
	results, err := Convert(KindAudiobook, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsAlbums {
		t.Fatalf("kind=%q", results.Kind)
	}
	a := results.Value.(*domain.Page[domain.AlbumSummary]).Items[0]
	if a.ID == nil || *a.ID != 5 {
		t.Fatalf("album=%+v", a)
	}
}
