package ai_recommend_song

import (
	"strings"
	"testing"
)

const fixedResponse = `{"status":1,"errcode":0,"data":{"card_info":{"card_title":"卡片","card_id":7},"list":[
  {"mixsongid":"MIX","album_audio_id":"ALB_AUDIO","audio_id":9,"songname":"歌","author_name":"外部",
   "filename":"f.mp3","ori_audio_name":"原名","official_songname":"官方名","suffix_audio_name":" (Live)",
   "rec_info":"推荐","nick_name":"用户","userid":3,"user_pic":"u/{size}","cover_pic":"cp/{size}","pic":"p/{size}",
   "publish_date":"2020","language":"国语","is_publish":1,"is_original":2,
   "album_info":{"album_id":"ALB","album_name":"专辑","sizable_cover":"c/{size}"},
   "authors":[{"author_id":1,"author_name":"甲","is_publish":1,"sizable_avatar":"a/{size}"}],
   "audio_info":{"hash":"H","hash_128":"H128","hash_320":"H320","hash_flac":"HF","hash_high":"HH",
     "hash_super":"HS","hash_dolby_448":"HD448","hash_dolby_640":"HD640","hash_dolby_768":"HD768",
     "hash_multichannel":"HMC","hash_vinylrecord":"HVR",
     "filesize_128":1,"timelength":1000,"timelength_128":1001,"timelength_320":1002,
     "timelength_flac":1003,"timelength_high":1004,"timelength_super":1005,
     "timelength_dolby_448":1006,"timelength_dolby_640":1007,"timelength_dolby_768":1008,
     "timelength_multichannel":1009,"timelength_vinylrecord":1010,
     "privilege":8,"privilege_128":7,"privilege_320":6,"privilege_flac":5,"privilege_high":4,
     "privilege_super":3,"privilege_dolby_448":2,"privilege_dolby_640":1,"privilege_dolby_768":9,
     "privilege_multichannel":10,"privilege_vinylrecord":11,
     "bitrate":128,"bitrate_flac":900,"bitrate_high":256,"bitrate_super":1000,
     "bitrate_dolby_448":448,"bitrate_dolby_640":640,"bitrate_dolby_768":768,
     "bitrate_multichannel":1200,"bitrate_vinylrecord":1400,
     "extname":"mp3","extname_super":"dsd","pay_type":2,"fail_process":3,"old_cpy":1,"audio_id":77,
     "trans_param":{"ogg_128_hash":"OGG","ogg_128_filesize":5,"union_cover":"r/{size}","cid":99},
     "audio_extra":1},
   "extra_key":2
}]}}`

func TestConvertFixedVector(t *testing.T) {
	got, err := Convert([]byte(fixedResponse))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if got.CardInfo == nil || got.CardInfo.CardTitle != "卡片" || got.CardInfo.CardID == nil || *got.CardInfo.CardID != 7 {
		t.Fatalf("card_info=%+v", got.CardInfo)
	}
	if len(got.Songs) != 1 {
		t.Fatalf("songs=%d", len(got.Songs))
	}
	song := got.Songs[0]
	if song.ID != "MIX" || song.Hash != "H" || song.Title != "歌" ||
		song.AlbumID != "ALB" || song.AlbumTitle == nil || *song.AlbumTitle != "专辑" ||
		song.CoverURL != "c/240" || song.Privilege == nil || *song.Privilege != 8 {
		t.Errorf("summary=%+v", song.SongSummary)
	}
	if song.DurationMS == nil || *song.DurationMS != 1000 {
		t.Errorf("duration=%v，应取 audio_info.timelength", song.DurationMS)
	}
	if len(song.Artists) != 1 || song.Artists[0].ID == nil || *song.Artists[0].ID != 1 ||
		song.Metadata.Artists[0].AvatarURL == nil || *song.Metadata.Artists[0].AvatarURL != "a/240" {
		t.Errorf("artists=%+v", song.Metadata.Artists)
	}
	m := song.Metadata
	if m.AudioID == nil || *m.AudioID != 9 || m.PublicationCode == nil || *m.PublicationCode != 1 ||
		m.OriginalityCode == nil || *m.OriginalityCode != 2 ||
		m.PaymentType == nil || *m.PaymentType != 2 ||
		m.FailureCode == nil || *m.FailureCode != 3 ||
		m.OldCopyrightCode == nil || *m.OldCopyrightCode != 1 {
		t.Errorf("metadata=%+v", m)
	}
	if m.Language == nil || *m.Language != "国语" ||
		m.PublishedAt == nil || *m.PublishedAt != "2020" ||
		m.OriginalTitle == nil || *m.OriginalTitle != "原名" ||
		m.OfficialTitle == nil || *m.OfficialTitle != "官方名" ||
		m.TitleSuffix == nil || *m.TitleSuffix != " (Live)" {
		t.Errorf("text fields=%+v", m)
	}
	if m.Rights.CoverURL == nil || *m.Rights.CoverURL != "r/240" ||
		m.Rights.CopyrightAttributes != nil {
		t.Errorf("rights=%+v", m.Rights)
	}
	// 1 ogg + 10 档。
	if len(m.Resources) != 11 {
		t.Fatalf("resources=%d，期望 11", len(m.Resources))
	}
	want := []string{"ogg_128", "128", "320", "flac", "high", "super", "dolby_448", "dolby_640", "dolby_768", "multichannel", "vinylrecord"}
	for i, quality := range want {
		if m.Resources[i].Quality != quality {
			t.Errorf("resources[%d]=%q，期望 %q", i, m.Resources[i].Quality, quality)
		}
	}
	if r := m.Resources[1]; r.DurationMS == nil || *r.DurationMS != 1001 ||
		r.BitRateBPS == nil || *r.BitRateBPS != 128000 || r.PaymentType != nil || r.FailureCode != nil ||
		r.Extension == nil || *r.Extension != "mp3" {
		t.Errorf("128 档=%+v", r)
	}
	if r := m.Resources[10]; r.BitRateBPS == nil || *r.BitRateBPS != 1400000 ||
		r.Privilege == nil || *r.Privilege != 11 {
		t.Errorf("vinylrecord 档=%+v", r)
	}
	rec := m.Recommendation
	if rec.Detail != "推荐" || rec.Headline != "" ||
		rec.Curator == nil || rec.Curator.ID == nil || *rec.Curator.ID != 3 ||
		rec.Curator.Name != "用户" || rec.Curator.AvatarURL != "u/240" ||
		rec.ArtworkURL == nil || *rec.ArtworkURL != "cp/240" {
		t.Errorf("recommendation=%+v", rec)
	}
	ext := string(m.ProviderExtension)
	if !strings.Contains(ext, "cid") || !strings.Contains(ext, "extra_key") ||
		!strings.Contains(ext, "audio_extra") {
		t.Errorf("provider_extension=%s", ext)
	}
	for _, consumed := range []string{"union_cover", "hash_128", "sizable_cover", "rec_info"} {
		if strings.Contains(ext, consumed) {
			t.Errorf("provider_extension 不应含 %q: %s", consumed, ext)
		}
	}
}

func TestConvertIdentityFallbacks(t *testing.T) {
	raw := `{"status":1,"errcode":0,"data":{"list":[
      {"album_audio_id":"A2","audio_info":{"hash":""},"author_name":"外部"},
      {"audio_info":{"hash":"H3"},"authors":[]}
    ]}}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got.Songs[0].ID != "A2" || got.Songs[0].Hash != "" {
		t.Errorf("album_audio_id 回退/空 hash 保留失败: %+v", got.Songs[0].SongSummary)
	}
	if len(got.Songs[0].Artists) != 1 || got.Songs[0].Artists[0].Name != "外部" {
		t.Errorf("author_name 回退失败: %+v", got.Songs[0].Artists)
	}
	if got.Songs[1].ID != "H3" || len(got.Songs[1].Artists) != 0 {
		t.Errorf("hash 回退失败: %+v", got.Songs[1].SongSummary)
	}
	if got.CardInfo != nil {
		t.Errorf("缺 card_info 应为 nil: %+v", got.CardInfo)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"errcode":20010}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`x`)); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
	if _, err := Convert([]byte(`{"status":1,"errcode":0,"data":{"list":[{"album_info":{"album_id":{}}}]}}`)); err == nil {
		t.Fatal("字段类型错误应报错")
	}
}
