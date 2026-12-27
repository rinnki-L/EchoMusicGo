package blacklist_list

import (
	"strings"
	"testing"

	"probe/apierr"
)

func TestConvertSongPage(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"label":"song","source":3,"page":"1","pagesize":20,"total":"2","items":[
{"song_k":"ABC123","song_v":"{\"n\":\"某歌\",\"m\":\"9007199254740993\",\"t\":\"1700000000\"}","extra":"x"},
42
]}}`
	page, err := Convert([]byte(raw), LabelSong)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if page.Label != LabelSong || page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 20 {
		t.Fatalf("meta=%+v", page)
	}
	if page.Total == nil || *page.Total != 2 {
		t.Fatalf("total=%v", page.Total)
	}
	if string(page.ResponseLabel) != `"song"` || string(page.Source) != "3" {
		t.Fatalf("response_label/source=%s/%s", page.ResponseLabel, page.Source)
	}
	if _, ok := page.ProviderFields["items"]; ok {
		t.Fatal("provider_fields 不应包含 items")
	}
	if _, ok := page.ProviderFields["label"]; !ok {
		t.Fatal("provider_fields 应保留 label")
	}
	if len(page.Items) != 2 {
		t.Fatalf("items=%d", len(page.Items))
	}
	e := page.Items[0]
	if e.Key == nil || *e.Key != "ABC123" || e.Name == nil || *e.Name != "某歌" ||
		e.MixSongID == nil || *e.MixSongID != "9007199254740993" || e.CreatedAt == nil || *e.CreatedAt != "1700000000" {
		t.Fatalf("entry0=%+v", e)
	}
	if !strings.Contains(string(e.SourceRecord), "extra") {
		t.Fatalf("source_record 应保留原始行: %s", e.SourceRecord)
	}
	// 非对象元素：保留为原始记录，字段为 nil，不丢弃整页。
	e1 := page.Items[1]
	if e1.Key != nil || string(e1.SourceRecord) != "42" {
		t.Fatalf("entry1=%+v", e1)
	}
}

func TestConvertSingerNullMetadata(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"items":[{"singer_k":"88","singer_v":null}]}}`
	page, err := Convert([]byte(raw), LabelSinger)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	e := page.Items[0]
	if e.Key == nil || *e.Key != "88" || e.Name != nil || e.MixSongID != nil {
		t.Fatalf("entry=%+v", e)
	}
	if page.Page != nil || page.PageSize != nil || page.Total != nil {
		t.Fatalf("缺失分页元数据应 nil: %+v", page)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":30001}`), LabelSong); err == nil || err.Kind != apierr.KindBusiness {
		t.Fatalf("business: %v", err)
	}
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{"items":"x"}}`,
	} {
		if _, err := Convert([]byte(raw), LabelSong); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}

func TestLabelMethods(t *testing.T) {
	if LabelSong.Name() != "song" || LabelSong.Source() != 3 {
		t.Fatal("song label")
	}
	if LabelSinger.Name() != "singer" || LabelSinger.Source() != 4 {
		t.Fatal("singer label")
	}
	if Label("x").Valid() {
		t.Fatal("非法 label 应无效")
	}
}
