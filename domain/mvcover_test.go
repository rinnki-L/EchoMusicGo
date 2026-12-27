package domain

import (
	"encoding/json"
	"testing"
)

// TestMvSummaryCoverURLDecode 锁定 MvSummary 新增 cover_url 字段（domain.rs:87-96）
// 的 JSON 契约：thumbnail_file 与 cover_url 并存，各自独立解码。
func TestMvSummaryCoverURLDecode(t *testing.T) {
	var m MvSummary
	raw := `{"id":"5","hash":"vh","title":"mv","artists":[],
		"duration_ms":"1000","thumbnail_file":"f.jpg",
		"cover_url":"https://imge.kugou.com/mvhdpic/400/f.jpg"}`
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	if m.ThumbnailFile != "f.jpg" {
		t.Fatalf("thumbnail_file=%q", m.ThumbnailFile)
	}
	if m.CoverURL != "https://imge.kugou.com/mvhdpic/400/f.jpg" {
		t.Fatalf("cover_url=%q", m.CoverURL)
	}
}
