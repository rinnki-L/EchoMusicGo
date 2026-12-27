package youth_listen_rank

import "testing"

// 对齐上游 youth_listen_rank.rs:178-201。
func TestAbsentCountsAndResourcesKeepRows(t *testing.T) {
	page, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"lists":[{"album_audio_id":9007199254740993,"name":"Song","hash_sq":"lossless-only","privilege_320":10}]}}`))
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items=%d", len(page.Items))
	}
	if page.Items[0].ID != "9007199254740993" {
		t.Fatalf("id=%q", page.Items[0].ID)
	}
	var lossless, high bool
	for _, r := range page.Items[0].Metadata.Resources {
		if r.Hash != nil && *r.Hash == "lossless-only" && r.SizeBytes == nil {
			lossless = true
		}
		if r.Quality == "high" && r.Privilege != nil && *r.Privilege == 10 && r.Hash == nil {
			high = true
		}
	}
	if !lossless || !high {
		t.Fatalf("resources not mapped: %+v", page.Items[0].Metadata.Resources)
	}
}

func TestBusinessErrorsTakePriority(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":12345,"data":{"lists":"invalid"}}`))
	if err == nil || err.Code == nil || *err.Code != 12345 {
		t.Fatalf("want business 12345, got %+v", err)
	}
}

func TestTitleStripsSingerPrefix(t *testing.T) {
	page, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"lists":[{"album_audio_id":"1","name":"张三 - 歌名","singername":"张三"}]}}`))
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("convert: %v", err)
	}
	if page.Items[0].Title != "歌名" {
		t.Fatalf("title=%q", page.Items[0].Title)
	}
}
