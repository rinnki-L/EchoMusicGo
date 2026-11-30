package rank_audio

import "testing"

func TestConvertFixedVector(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"total":1,"songlist":[{
      "album_audio_id":"123","album_id":"ALB","audio_id":77,"songname":"歌",
      "authors":[{"author_id":5,"author_name":"歌手","sizable_avatar":"https://img/{size}/a.jpg"}],
      "audio_info":{
        "hash_128":"H128","duration_128":"156000","filesize_128":1000,"bitrate":"320","extname":"mp3",
        "hash_320":"H320","duration_320":157000,
        "hash_flac":"HFLAC","duration_flac":158000,"bitrate_flac":900,
        "hash_high":"HHIGH","hash_super":"HSUPER","extname_super":"dsd"
      },
      "album_info":{"album_name":"专辑","sizable_cover":"https://img/{size}/cover.jpg"},
      "privilege_download":{"privilege":8,"privilege_128":7,"fail_process_128":1,"fail_process":2},
      "user_download":{"status_128":3},
      "trans_param":{"ogg_128_hash":"OGG","ogg_128_filesize":50,"cpy_attr0":"18446744073709551615"},
      "deprecated":{"pay_type":2,"old_cpy":4,"pay_type_128":6},
      "business":{"filename":"f.mp3","album_audio_remark":"备注","recommend_reason":"推荐","rank_id":"r1","issue":"i1","sort":3,"last_sort":4,"original_index":5,"last_original_index":6,"offset":-1,"rank_id_publish_date":"2020"},
      "mvdata":[{"id":"m1","hash":"MH","typ":2,"trk":"t1"}],
      "video_info":{"video_id":0,"video_hash":"VH","video_timelength":1000,"video_filesize":2000,"video_track":3},
      "remarks":[{"rel_album_audio_id":9,"remark":"版本","type":1}],
      "rank_cid":42,"is_publish":1,"has_obbligato":1
    }]}}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if got.Total == nil || *got.Total != 1 || len(got.Songs) != 1 {
		t.Fatalf("result=%+v", got)
	}
	song := got.Songs[0]
	if song.ID != "123" || song.Hash != "H128" || song.Title != "歌" || song.AlbumID != "ALB" ||
		song.AlbumTitle == nil || *song.AlbumTitle != "专辑" {
		t.Errorf("summary=%+v", song.SongSummary)
	}
	if song.DurationMS == nil || *song.DurationMS != 156000 {
		t.Errorf("duration=%v，数字字符串应精确解码", song.DurationMS)
	}
	if song.Privilege == nil || *song.Privilege != 8 || song.CoverURL != "https://img/240/cover.jpg" {
		t.Errorf("privilege/cover=%+v", song.SongSummary)
	}
	if len(song.Artists) != 1 || song.Artists[0].ID == nil || *song.Artists[0].ID != 5 ||
		song.Metadata.Artists[0].AvatarURL == nil || *song.Metadata.Artists[0].AvatarURL != "https://img/240/a.jpg" {
		t.Errorf("artists=%+v", song.Metadata.Artists)
	}
	m := song.Metadata
	if m.AudioID == nil || *m.AudioID != 77 || m.PublicationCode == nil || *m.PublicationCode != 1 ||
		m.HasAccompaniment == nil || !*m.HasAccompaniment ||
		m.PaymentType == nil || *m.PaymentType != 2 ||
		m.FailureCode == nil || *m.FailureCode != 2 ||
		m.OldCopyrightCode == nil || *m.OldCopyrightCode != 4 {
		t.Errorf("metadata=%+v", m)
	}
	if m.Rights.CopyrightAttributes == nil || *m.Rights.CopyrightAttributes != 18446744073709551615 {
		t.Errorf("rights=%+v", m.Rights)
	}
	if len(m.Resources) != 6 {
		t.Fatalf("resources=%d，期望 1 ogg + 5 档", len(m.Resources))
	}
	r320 := m.Resources[2]
	if r320.Quality != "320" || r320.DurationMS == nil || *r320.DurationMS != 157000 {
		t.Errorf("320 档=%+v", r320)
	}
	// privilege_320 / pay_type_320 缺省 → nil，不是零值。
	if r320.Privilege != nil || r320.PaymentType != nil {
		t.Errorf("320 缺省字段应为 nil: %+v", r320)
	}
	r128 := m.Resources[1]
	if r128.Privilege == nil || *r128.Privilege != 7 || r128.FailureCode == nil || *r128.FailureCode != 1 ||
		r128.DownloadStatus == nil || *r128.DownloadStatus != 3 || r128.BitRateBPS == nil || *r128.BitRateBPS != 320000 {
		t.Errorf("128 档=%+v", r128)
	}
	if len(m.Videos) != 2 || m.Videos[0].ID == nil || *m.Videos[0].ID != "m1" ||
		m.Videos[1].Hash == nil || *m.Videos[1].Hash != "VH" ||
		m.Videos[1].Track == nil || *m.Videos[1].Track != "3" ||
		m.Videos[1].DurationMS == nil || *m.Videos[1].DurationMS != 1000 {
		t.Errorf("videos=%+v", m.Videos)
	}
	if m.Ranking == nil || m.Ranking.RankID != "r1" || m.Ranking.Issue != "i1" ||
		m.Ranking.RankCID == nil || *m.Ranking.RankCID != 42 ||
		m.Ranking.Position == nil || *m.Ranking.Position != 3 ||
		m.Ranking.Change == nil || *m.Ranking.Change != -1 {
		t.Errorf("ranking=%+v", m.Ranking)
	}
	if len(m.RelatedVersions) != 1 || m.RelatedVersions[0].AlbumAudioID != "9" ||
		m.RelatedVersions[0].Remark != "版本" || m.RelatedVersions[0].Kind == nil || *m.RelatedVersions[0].Kind != 1 {
		t.Errorf("related=%+v", m.RelatedVersions)
	}
	if m.Recommendation.Headline != "推荐" {
		t.Errorf("recommendation=%+v", m.Recommendation)
	}
}

func TestConvertVideoCondition(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"songlist":[{"video_info":{"video_id":5}}]}}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Songs[0].Metadata.Videos) != 1 {
		t.Fatalf("video_id 非零应生成视频引用: %+v", got.Songs[0].Metadata.Videos)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":30001,"data":{}}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	for _, raw := range []string{`x`, `{"status":1,"error_code":0}`} {
		if _, err := Convert([]byte(raw)); err == nil {
			t.Errorf("输入 %q 应报解码错误", raw)
		}
	}
}
