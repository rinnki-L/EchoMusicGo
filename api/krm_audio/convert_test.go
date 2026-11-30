package krm_audio

import "testing"

func TestConvertFixedVector(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":[
      {"base":{"album_audio_id":"55","album_id":"ALB","songname":"歌","album_name":"基地专辑","language":"国语","publish_date":"2008"},
       "album_info":{"album_name":"专辑","cover":"https://img/{size}/c.jpg","publish_date":"2008-10"},
       "authors":[{"base":{"author_id":5,"author_name":"歌手","avatar":"https://img/{size}/a.jpg","is_publish":1}}],
       "extra":{"lyrics":"词","composer":"曲","bpm":115.5,"bpm_type":"fast","bpm_desc":"快"}},
      {"__status":1},
      {"__status":1,"base":{"album_audio_id":"66","songname":"无专辑"}},
      {"base":{"album_audio_id":"77","songname":"字段全空"}}
    ]}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("记录数=%d，期望 3（__status=1 且无 base 的跳过）", len(got))
	}
	first := got[0]
	if first.ID != "55" || first.Title != "歌" || first.AlbumID != "ALB" ||
		first.AlbumTitle != "专辑" || first.CoverURL != "https://img/240/c.jpg" {
		t.Errorf("presentation=%+v", first)
	}
	info := first.Information
	if info.PublishedAt == nil || *info.PublishedAt != "2008" ||
		info.AlbumPublishedAt == nil || *info.AlbumPublishedAt != "2008-10" ||
		info.Language == nil || *info.Language != "国语" ||
		info.Lyricist == nil || *info.Lyricist != "词" ||
		info.Composer == nil || *info.Composer != "曲" ||
		info.BPM == nil || *info.BPM != 115.5 ||
		info.TempoCode == nil || *info.TempoCode != "fast" ||
		info.TempoDescription == nil || *info.TempoDescription != "快" {
		t.Errorf("information=%+v", info)
	}
	if len(first.Artists) != 1 || first.Artists[0].ID == nil || *first.Artists[0].ID != 5 ||
		first.Artists[0].AvatarURL == nil || *first.Artists[0].AvatarURL != "https://img/240/a.jpg" ||
		first.Artists[0].PublicationCode == nil || *first.Artists[0].PublicationCode != 1 {
		t.Errorf("artists=%+v", first.Artists)
	}
	// album_info=null → base.album_name 与空封面。
	second := got[1]
	if second.AlbumTitle != "" || second.CoverURL != "" || second.ID != "66" {
		t.Errorf("album_info 缺失回退失败: %+v", second)
	}
	if second.Information.BPM != nil || second.Information.Composer != nil {
		t.Errorf("缺 extra 应为 nil: %+v", second.Information)
	}
	if len(got[2].Artists) != 0 {
		t.Errorf("无 authors 应为空切片: %+v", got[2].Artists)
	}
}

func TestConvertEmptyAndErrors(t *testing.T) {
	for _, raw := range []string{`{"status":1,"error_code":0}`, `{"status":1,"error_code":0,"data":null}`} {
		got, err := Convert([]byte(raw))
		if err != nil || len(got) != 0 {
			t.Errorf("输入 %q: %+v %v", raw, got, err)
		}
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":20010}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`x`)); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
	if _, err := Convert([]byte(`{"status":1,"error_code":0,"data":[{"base":{"album_audio_id":{}}}]}`)); err == nil {
		t.Fatal("字段类型错误应报错")
	}
}
