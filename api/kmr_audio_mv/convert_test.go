package kmr_audio_mv

import "testing"

func TestConvertFixedVector(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":[[
      {"is_publish":1,"is_ugc":0,"is_short":0,"is_other":0,"__status":1,
       "video_id":5,"album_audio_id":7,"mv_name":"MV","singer":"歌手","hdpic":"c/{size}",
       "desc":"d","publish_time":"2020","duration":1000,"play_times":2,"collection_total":3,
       "download_total":4,"is_recommend":1,"remark":"版",
       "authors":[{"author_id":1,"author_name":"甲","sizable_avatar":"a/{size}","x":1}],
       "tags":[{"tag_id":2,"tag_name":"标签","y":2}],
       "h264":{"fhd_hash":"FH","fhd_width":1920,"hd_hash":"HD","ld_hash":"LD"},
       "h265":{"hd_hash":"H5"},
       "mkv":{"sd_hash":"SD"},
       "row_extra":9}
    ],[
      {"is_publish":1,"is_ugc":1,"is_short":4,"is_other":0,"__status":1,"h264":{}}
    ]]}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("videos=%d", len(got))
	}
	v := got[0]
	if v.ID == nil || *v.ID != 5 || v.SongID == nil || *v.SongID != 7 ||
		v.Title != "MV" || v.Artist != "歌手" || v.CoverURL != "c/240" ||
		v.Description != "d" || v.PublishedAt != "2020" || v.Edition != "版" {
		t.Errorf("video=%+v", v)
	}
	if v.DurationMS == nil || *v.DurationMS != 1000 || v.PlayCount == nil || *v.PlayCount != 2 ||
		v.CollectionCount == nil || *v.CollectionCount != 3 || v.DownloadCount == nil || *v.DownloadCount != 4 ||
		v.RecommendationCode == nil || *v.RecommendationCode != 1 {
		t.Errorf("counts=%+v", v)
	}
	if v.AudioFallbackEligible == nil || !*v.AudioFallbackEligible {
		t.Errorf("eligible=%v", v.AudioFallbackEligible)
	}
	if v.AudioFallbackFacts == nil || v.AudioFallbackFacts.PublishedCode == nil ||
		*v.AudioFallbackFacts.PublishedCode != 1 || v.AudioFallbackFacts.StatusCode == nil ||
		*v.AudioFallbackFacts.StatusCode != 1 {
		t.Errorf("facts=%+v", v.AudioFallbackFacts)
	}
	wantSources := []struct{ quality, codec, hash string }{
		{"fhd", "H.264", "FH"}, {"hd", "H.264", "HD"}, {"ld", "H.264", "LD"},
		{"hd", "H.265", "H5"}, {"sd", "MKV", "SD"},
	}
	if len(v.Sources) != len(wantSources) {
		t.Fatalf("sources=%+v", v.Sources)
	}
	for i, want := range wantSources {
		if v.Sources[i].Quality != want.quality || v.Sources[i].Codec != want.codec || v.Sources[i].Hash != want.hash {
			t.Errorf("source[%d]=%+v，期望 %+v", i, v.Sources[i], want)
		}
	}
	if len(v.Sources) > 0 && (v.Sources[0].Width == nil || *v.Sources[0].Width != 1920) {
		t.Errorf("width=%v", v.Sources[0].Width)
	}
	if len(v.Encodings) != 3 || v.Encodings[0].Codec != "H.264" || v.Encodings[2].Codec != "MKV" ||
		v.Encodings[0].Facts["fhd_hash"] != "FH" {
		t.Errorf("encodings=%+v", v.Encodings)
	}
	if len(v.Artists) != 1 || v.Artists[0].ID == nil || *v.Artists[0].ID != 1 ||
		v.Artists[0].AvatarURL != "a/240" || v.Artists[0].Extension["x"] == nil {
		t.Errorf("artists=%+v", v.Artists)
	}
	if len(v.Tags) != 1 || v.Tags[0].TagID == nil || *v.Tags[0].TagID != 2 ||
		v.Tags[0].Extension["y"] == nil {
		t.Errorf("tags=%+v", v.Tags)
	}
	if v.Extension["row_extra"] == nil {
		t.Errorf("row extension=%+v", v.Extension)
	}
	second := got[1]
	if second.AudioFallbackEligible == nil || *second.AudioFallbackEligible {
		t.Errorf("ugc/short 非零应不 eligible: %v", second.AudioFallbackEligible)
	}
}

func TestConvertEligibilityMissingFields(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":[[{"is_publish":1,"is_ugc":0,"is_short":0}]]}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got[0].AudioFallbackEligible != nil {
		t.Errorf("缺 is_other 时 eligible 应为 nil: %v", *got[0].AudioFallbackEligible)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":5}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`x`)); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
	if got, err := Convert([]byte(`{"status":1,"error_code":0}`)); err != nil || len(got) != 0 {
		t.Fatalf("缺 data=%+v %v", got, err)
	}
}
