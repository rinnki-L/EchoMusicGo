package artist_albums

import "testing"

func TestConvertFixedVector(t *testing.T) {
	raw := `{"status":1,"error_code":0,"total":2,"data":[
      {"album_id":7,"album_name":"A","author_name":"回退","authors":[{"author_id":1,"author_name":"甲"},{"author_id":2,"author_name":""}],"sizable_cover":"c/{size}","publish_date":"2020"},
      {"album_name":"B","author_name":"乙","authors":[]}
    ]}`
	got, err := Convert([]byte(raw), 2, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got.Page == nil || *got.Page != 2 || got.PageSize == nil || *got.PageSize != 30 ||
		got.Total == nil || *got.Total != 2 || len(got.Items) != 2 {
		t.Fatalf("page=%+v", got)
	}
	a := got.Items[0]
	if a.ID == nil || *a.ID != 7 || a.Title != "A" || a.CoverURL != "c/240" || a.PublishedAt != "2020" {
		t.Errorf("album=%+v", a)
	}
	if len(a.Artists) != 1 || a.Artists[0].ID == nil || *a.Artists[0].ID != 1 {
		t.Errorf("authors 空名应跳过: %+v", a.Artists)
	}
	b := got.Items[1]
	if b.ID != nil || len(b.Artists) != 1 || b.Artists[0].ID != nil || b.Artists[0].Name != "乙" {
		t.Errorf("author_name 回退失败: %+v", b)
	}
	if b.SongCount != nil {
		t.Errorf("song_count 应为 nil: %v", b.SongCount)
	}
}

func TestConvertEmptyAndErrors(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":null}`), 1, 30)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("空列表=%+v %v", got, err)
	}
	got, err = Convert([]byte(`{"status":1,"error_code":0}`), 1, 30)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("缺 data=%+v %v", got, err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":88,"data":[]}`), 1, 30); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`x`), 1, 30); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
}
