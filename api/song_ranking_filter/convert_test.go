package song_ranking_filter

import (
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[
		{"area":1,"count":10,"platform":2,"top_ranking":3,"logo_pic":"lg","name":"榜",
		 "platform_name":"酷狗","share_pic":"sp","extra":"x"},
		{"platform":5}
	],"total":2,"cursor":"c"}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.List) != 2 {
		t.Fatalf("list=%d", len(got.List))
	}
	a := got.List[0]
	if a.Area == nil || *a.Area != 1 || a.Count == nil || *a.Count != 10 ||
		a.Platform == nil || *a.Platform != 2 || a.TopRanking == nil || *a.TopRanking != 3 {
		t.Fatalf("数值字段不符: %+v", a)
	}
	if a.LogoPic != "lg" || a.Name != "榜" || a.PlatformName != "酷狗" || a.SharePic != "sp" {
		t.Fatalf("文本字段不符: %+v", a)
	}
	if _, ok := a.ProviderExtension["extra"]; !ok {
		t.Fatalf("achievement extension 缺 extra: %v", a.ProviderExtension)
	}
	if got.List[1].Platform == nil || *got.List[1].Platform != 5 || got.List[1].Area != nil {
		t.Fatalf("第二条不符: %+v", got.List[1])
	}
	if _, ok := got.ProviderExtension["total"]; !ok {
		t.Fatalf("ranking extension 缺 total: %v", got.ProviderExtension)
	}
	if _, ok := got.ProviderExtension["list"]; ok {
		t.Fatal("list 不应进 ranking extension")
	}
}

func TestConvertEmptyAndNull(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"errcode":0}`,
		`{"status":1,"errcode":0,"data":null}`,
		`{"status":1,"errcode":0,"data":{}}`,
		`{"status":1,"errcode":0,"data":"not-object"}`,
	} {
		got, err := Convert([]byte(raw))
		if err != nil {
			t.Fatalf("%s -> %v", raw, err)
		}
		if len(got.List) != 0 {
			t.Fatalf("%s -> list=%d", raw, len(got.List))
		}
	}
}

// data 里的 list 含坏元素 → object 语义回退零值 Ranking（不报错）。
func TestConvertBadListElementFallsBackToEmpty(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"list":[123]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.List) != 0 {
		t.Fatalf("坏元素应回退空: %+v", got.List)
	}
}

func TestConvertBusinessAndDecode(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"errcode":20010,"data":{}}`))
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 20010 {
		t.Fatalf("应 business(20010): %v", err)
	}
	if _, err := Convert([]byte("not json")); err == nil {
		t.Fatal("坏 JSON 应 decode")
	}
}
