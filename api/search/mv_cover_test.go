package search

import (
	"testing"

	"probe/domain"
)

// TestConvertMvRowCoverURL 对齐 search.rs:682-687：Pic 非空时拼成
// https://imge.kugou.com/mvhdpic/400/<Pic>，为空时 CoverURL 也为空。
func TestConvertMvRowCoverURL(t *testing.T) {
	cases := []struct {
		name      string
		pic       string
		wantCover string
	}{
		{"thumbnail_joined", "abc.jpg", "https://imge.kugou.com/mvhdpic/400/abc.jpg"},
		{"empty_thumbnail", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"status":1,"error_code":0,"data":{"lists":[
				{"MvID":1,"MvHash":"h","MvName":"mv","Singers":[],"Duration":1,"Pic":"` + tc.pic + `"}]}}`
			results, err := Convert(KindMv, []byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			m := results.Value.(*domain.Page[domain.MvSummary]).Items[0]
			if m.CoverURL != tc.wantCover {
				t.Fatalf("CoverURL=%q，期望 %q", m.CoverURL, tc.wantCover)
			}
			// ThumbnailFile 保留原始 Pic（不替换、不改写）。
			if m.ThumbnailFile != tc.pic {
				t.Fatalf("ThumbnailFile=%q，期望原始 %q", m.ThumbnailFile, tc.pic)
			}
		})
	}
}
