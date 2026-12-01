package video_detail

import "testing"

func TestConvertResolutionsAndSources(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{
		"video_id":11,"album_audio_id":22,"video_name":"我的MV","author_name":"歌手","hdpic":"http://img/{size}.jpg",
		"timelength":180000,"play_times":100,"remark":"ed","intro":"desc",
		"ld_hash":"aaaa","hd_hash":"bbbb","hd_width":1920,"hd_height":1080,
		"ld_hash_265":"cccc","mkv_hd_hash":"dddd","mkv_hd_width":1280
	}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("len=%d", len(got))
	}
	v := got[0]
	if v.Title != "我的MV" || v.Artist != "歌手" || v.ID == nil || *v.ID != 11 || v.SongID == nil || *v.SongID != 22 {
		t.Fatalf("video=%+v", v)
	}
	if v.CoverURL != "http://img/240.jpg" {
		t.Fatalf("cover=%q", v.CoverURL)
	}
	// sources: H.264 有 hd+ld；H.265 有 ld；MKV 有 hd。
	var h264, h265, mkv int
	for _, s := range v.Sources {
		switch s.Codec {
		case "H.264":
			h264++
		case "H.265":
			h265++
		case "MKV":
			mkv++
		}
	}
	if h264 != 2 || h265 != 1 || mkv != 1 {
		t.Fatalf("sources=%+v", v.Sources)
	}
	if len(v.Encodings) != 3 || v.Encodings[0].Codec != "H.264" {
		t.Fatalf("encodings=%+v", v.Encodings)
	}
}

func TestConvertError(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":20018}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`not json`)); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
}
