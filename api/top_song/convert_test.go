package top_song

import "testing"

func TestConvertFixedVector(t *testing.T) {
	raw := `{"status":1,"error_code":0,"total":1,"data":[{
      "album_audio_id":"100","album_id":"ALB","audio_id":9,"hash":"MAIN","songname":"歌",
      "album_name":"专辑","album_sizable_cover":"https://img/{size}/c.jpg",
      "filename":"f.mp3","album_audio_remark":"备注","recommend_reason":"推荐","publish_date":"2020",
      "authors":[{"author_id":5,"author_name":"歌手","sizable_avatar":"https://img/{size}/a.jpg","is_publish":1}],
      "trans_param":{"union_cover":"https://img/{size}/r.jpg","songname_suffix":" (Live)","cpy_attr0":"18446744073709551615","ogg_320_hash":"OGG320","ogg_320_filesize":77},
      "privilege":8,"pay_type":2,"old_cpy":1,"fail_process":3,"has_obbligato":1,
      "timelength":265000,"bitrate":128,"bitrate_flac":900,"bitrate_high":256,"bitrate_super":1000,
      "extname":"mp3","extname_super":"dsd",
      "video_hash":"VH","video_id":11,"video_track":3,"video_timelength":1000,"video_filesize":2000,
      "remarks":[{"rel_album_audio_id":7,"remark_type":2,"remark":"版本","is_defaut_alias":1}],
      "rank_id":"r1","issue":"i1","rank_cid":5,"sort":6,"last_sort":7,"offset":-1,
      "hash_128":"H128","filesize_128":1000,"timelength_128":265000,"privilege_128":7,"pay_type_128":2,"fail_process_128":3,"status_128":0,
      "hash_320":"H320","hash_flac":"HFLAC","hash_high":"HHIGH","hash_super":"HSUPER"
    }]}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if got.Total == nil || *got.Total != 1 || len(got.Songs) != 1 {
		t.Fatalf("result=%+v", got)
	}
	song := got.Songs[0]
	if song.ID != "100" || song.Hash != "MAIN" || song.Title != "歌" ||
		song.AlbumTitle == nil || *song.AlbumTitle != "专辑" || song.AlbumID != "ALB" {
		t.Errorf("summary=%+v", song.SongSummary)
	}
	if song.DurationMS == nil || *song.DurationMS != 265000 || song.CoverURL != "https://img/240/c.jpg" {
		t.Errorf("duration/cover=%+v", song.SongSummary)
	}
	m := song.Metadata
	if m.TitleSuffix == nil || *m.TitleSuffix != " (Live)" ||
		m.PublishedAt == nil || *m.PublishedAt != "2020" ||
		m.PaymentType == nil || *m.PaymentType != 2 ||
		m.FailureCode == nil || *m.FailureCode != 3 ||
		m.OldCopyrightCode == nil || *m.OldCopyrightCode != 1 ||
		m.HasAccompaniment == nil || !*m.HasAccompaniment {
		t.Errorf("metadata=%+v", m.SongMetadata)
	}
	if m.Rights.CopyrightAttributes == nil || *m.Rights.CopyrightAttributes != 18446744073709551615 ||
		m.Rights.CoverURL == nil || *m.Rights.CoverURL != "https://img/240/r.jpg" {
		t.Errorf("rights=%+v", m.Rights)
	}
	// 1 档 ogg_320 + 5 档固定资源。
	if len(m.Resources) != 6 || m.Resources[0].Quality != "ogg_320" || m.Resources[5].Quality != "super" {
		t.Fatalf("resources=%+v", m.Resources)
	}
	r128 := m.Resources[1]
	if r128.Hash == nil || *r128.Hash != "H128" || r128.BitRateBPS == nil || *r128.BitRateBPS != 128000 ||
		r128.Privilege == nil || *r128.Privilege != 7 || r128.FailureCode == nil || *r128.FailureCode != 3 {
		t.Errorf("128 档=%+v", r128)
	}
	if len(m.Artists) != 1 || m.Artists[0].ID == nil || *m.Artists[0].ID != 5 ||
		m.Artists[0].AvatarURL == nil || *m.Artists[0].AvatarURL != "https://img/240/a.jpg" ||
		m.Artists[0].PublicationCode == nil || *m.Artists[0].PublicationCode != 1 {
		t.Errorf("artists=%+v", m.Artists)
	}
	if len(m.Videos) != 1 || m.Videos[0].ID == nil || *m.Videos[0].ID != "11" ||
		m.Videos[0].Track == nil || *m.Videos[0].Track != "3" ||
		m.Videos[0].SizeBytes == nil || *m.Videos[0].SizeBytes != 2000 {
		t.Errorf("videos=%+v", m.Videos)
	}
	if len(m.RelatedVersions) != 1 || m.RelatedVersions[0].AlbumAudioID != "7" ||
		m.RelatedVersions[0].Kind == nil || *m.RelatedVersions[0].Kind != 2 {
		t.Errorf("related=%+v", m.RelatedVersions)
	}
	if len(m.DefaultAliasCodes) != 1 || m.DefaultAliasCodes[0] == nil || *m.DefaultAliasCodes[0] != 1 {
		t.Errorf("aliases=%+v", m.DefaultAliasCodes)
	}
	if m.Chart.RankID != "r1" || m.Chart.Issue != "i1" || m.Chart.RankCID == nil || *m.Chart.RankCID != 5 ||
		m.Chart.Position == nil || *m.Chart.Position != 6 || m.Chart.Change == nil || *m.Chart.Change != -1 {
		t.Errorf("chart=%+v", m.Chart)
	}
}

func TestConvertEmptyTitleSuffixStaysSome(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":[{"trans_param":{"songname_suffix":""}}]}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got.Songs[0].Metadata.TitleSuffix == nil || *got.Songs[0].Metadata.TitleSuffix != "" {
		t.Errorf("空 suffix 应是 Some(\"\"): %v", got.Songs[0].Metadata.TitleSuffix)
	}
}

func TestConvertErrors(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0}`))
	if err != nil || len(got.Songs) != 0 {
		t.Fatalf("缺 data=%+v %v", got, err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":5}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`x`)); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
}
