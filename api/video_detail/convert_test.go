package video_detail

import (
	"testing"
)

// 固定向量：覆盖 H.264 压平、H.265/MKV 后缀、作者列表、扩展键、可选字段容错。
func TestConvertFixedVector(t *testing.T) {
	raw := []byte(`{
      "status":1,"error_code":0,
      "data":[{
        "video_id":"88","album_audio_id":"888",
        "hdpic":"https://img/{size}/cover.jpg",
        "play_times":"1000","collection_total":"20","download_total":"3",
        "is_recommend":1,"remark":"备注","video_name":"MV名","author_name":"歌手",
        "intro":"介绍","publish_date":"2020-01-01","timelength":"317400",
        "authors":[
          {"author_id":5,"author_name":"作者A","sizable_avatar":"https://img/{size}/a.jpg","extra":"x"},
          {"author_id":null,"author_name":123}
        ],
        "ld_hash":"H264LD","ld_width":"640","ld_height":"360","ld_filesize":"100","ld_bitrate":"200",
        "hd_hash":"H264HD",
        "ld_hash_265":"H265LD","ld_width_265":"1920","ld_height_265":"1080",
        "mkv_hd_hash":"MKVHD","mkv_hd_filesize":"999",
        "provider_key":"keep"
      }]
    }`)
	videos, err := Convert(raw)
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if len(videos) != 1 {
		t.Fatalf("视频数=%d", len(videos))
	}
	v := videos[0]
	if v.ID == nil || *v.ID != 88 || v.SongID == nil || *v.SongID != 888 {
		t.Errorf("id/song_id=%v/%v", v.ID, v.SongID)
	}
	if v.Title != "MV名" || v.Artist != "歌手" || v.CoverURL != "https://img/240/cover.jpg" {
		t.Errorf("title/artist/cover=%q/%q/%q", v.Title, v.Artist, v.CoverURL)
	}
	if v.DurationMS == nil || *v.DurationMS != 317400 || v.PlayCount == nil || *v.PlayCount != 1000 ||
		v.CollectionCount == nil || *v.CollectionCount != 20 || v.DownloadCount == nil || *v.DownloadCount != 3 ||
		v.RecommendationCode == nil || *v.RecommendationCode != 1 {
		t.Errorf("计数/推荐码不符: %+v", v)
	}
	if len(v.Artists) != 2 {
		t.Fatalf("作者数=%d", len(v.Artists))
	}
	if v.Artists[0].ID == nil || *v.Artists[0].ID != 5 || v.Artists[0].Name != "作者A" ||
		v.Artists[0].AvatarURL != "https://img/240/a.jpg" {
		t.Errorf("artist0=%+v", v.Artists[0])
	}
	if v.Artists[0].Extension["extra"] == nil {
		t.Errorf("作者扩展键未保留")
	}
	// 第二个作者作者名是数字 → text 语义 "123"，author_id null → nil。
	if v.Artists[1].ID != nil || v.Artists[1].Name != "123" {
		t.Errorf("artist1=%+v", v.Artists[1])
	}
	// 源顺序：H.264(fhd,hd,qhd,sd,ld) 但只有 ld/hd；再 H.265 ld；再 MKV hd。
	wantSources := []struct{ codec, quality string }{
		{"H.264", "hd"}, {"H.264", "ld"},
		{"H.265", "ld"},
		{"MKV", "hd"},
	}
	if len(v.Sources) != len(wantSources) {
		t.Fatalf("源数=%d: %+v", len(v.Sources), v.Sources)
	}
	for i, w := range wantSources {
		if v.Sources[i].Codec != w.codec || v.Sources[i].Quality != w.quality {
			t.Errorf("源[%d]=%+v，期望 %v/%v", i, v.Sources[i], w.codec, w.quality)
		}
	}
	// 三个编码事实齐全。
	if len(v.Encodings) != 3 || v.Encodings[0].Codec != "H.264" || v.Encodings[1].Codec != "H.265" || v.Encodings[2].Codec != "MKV" {
		t.Errorf("encodings=%+v", v.Encodings)
	}
	if v.Encodings[1].Facts.LDWidth == nil || *v.Encodings[1].Facts.LDWidth != 1920 {
		t.Errorf("h265 width=%v", v.Encodings[1].Facts.LDWidth)
	}
	// provider 扩展键进 Video.Extension。
	if _, ok := v.Extension["provider_key"]; !ok {
		t.Errorf("provider 扩展键未保留: %v", v.Extension)
	}
	if v.AudioFallbackFacts != nil || v.AudioFallbackEligible != nil {
		t.Errorf("video_detail 不应有 audio fallback 事实")
	}
}

func TestConvertEnvelopeErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"business", `{"status":2,"error_code":35002,"data":[]}`},
		{"missing-status", `{"error_code":0,"data":[]}`},
		{"bad-data-type", `{"status":1,"error_code":0,"data":"x"}`},
		{"bad-element", `{"status":1,"error_code":0,"data":[1]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Convert([]byte(tc.raw)); err == nil {
				t.Fatal("期望错误")
			}
		})
	}
}

func TestConvertNullAndEmptyData(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{}}`,
		`{"status":1,"error_code":0,"data":[]}`,
	} {
		videos, err := Convert([]byte(raw))
		if err != nil || len(videos) != 0 {
			t.Fatalf("raw=%s videos=%v err=%v", raw, videos, err)
		}
	}
}
