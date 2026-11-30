package video_barrage

import "testing"

func TestConvertParsesCommentPage(t *testing.T) {
	page, err := Convert([]byte(`{"status":1,"childrenid":"VID","list":[{"content":"mv"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if page.ResourceID != "VID" || len(page.Comments) != 1 || page.Comments[0].Content != "mv" {
		t.Fatalf("page=%+v", page)
	}
}
