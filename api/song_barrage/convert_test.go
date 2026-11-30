package song_barrage

import "testing"

func TestConvertParsesCommentPage(t *testing.T) {
	page, err := Convert([]byte(`{"status":1,"childrenid":"CID","count":"2767",
		"list":[{"special_child_name":"Song","content":"hi","like":{"count":"3"}}],
		"star_cmts":{"list":[{"content":"singer"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if page.ResourceID != "CID" || page.Total == nil || *page.Total != 2767 {
		t.Fatalf("page=%+v", page)
	}
	if len(page.Comments) != 1 || page.Comments[0].ResourceName != "Song" ||
		page.Comments[0].Likes.Count == nil || *page.Comments[0].Likes.Count != 3 {
		t.Fatalf("comments=%+v", page.Comments)
	}
	if len(page.SingerComments) != 1 || page.SingerComments[0].Content != "singer" {
		t.Fatalf("singer=%+v", page.SingerComments)
	}
}
