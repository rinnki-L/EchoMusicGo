package album_songs

import (
	"math"
	"testing"

	"probe/apierr"
)

const fixedResponse = `{
  "status": 1,
  "error_code": 0,
  "extra": {"disc_cnt": 2},
  "data": {
    "total": 3,
    "songs": [{
      "base": {"album_id": "11", "album_audio_id": "22", "audio_name": "歌曲"},
      "audio_info": {
        "hash": "MAIN", "hash_128": "H128", "hash_320": "H320",
        "hash_flac": "HFLAC", "hash_high": "HHIGH", "hash_super": "HSUPER",
        "extname": "mp3", "extname_super": "dsd",
        "duration": 265000, "duration_128": 260000, "duration_320": 261000,
        "duration_flac": 262000, "duration_high": 263000, "duration_super": 264000,
        "filesize_128": 1000, "filesize_320": 2000,
        "bitrate": 128, "bitrate_flac": 900, "bitrate_high": 256, "bitrate_super": 1000
      },
      "album_info": {"album_name": "专辑", "cover": "https://img/{size}/a.jpg"},
      "authors": [{"author_id": 5, "author_name": "歌手"}],
      "copyright": {"privilege": 8, "privilege_128": 7, "privilege_320": 6, "privilege_flac": 5},
      "deprecated": {"pay_type": 2, "old_cpy": 1},
      "trans_param": {
        "ogg_128_hash": "OGG128", "ogg_128_filesize": 500,
        "cpy_attr0": "18446744073709551615",
        "union_cover": "https://img/{size}/o.jpg"
      },
      "extend": {"disc": 1, "sort": 2, "has_obbligato": 1}
    }]
  }
}`

func TestConvertFixedVector(t *testing.T) {
	got, err := Convert([]byte(fixedResponse), 1, 30)
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if got.DiscCount == nil || *got.DiscCount != 2 {
		t.Errorf("disc_count=%v", got.DiscCount)
	}
	if got.Page.Page == nil || *got.Page.Page != 1 || got.Page.PageSize == nil || *got.Page.PageSize != 30 ||
		got.Page.Total == nil || *got.Page.Total != 3 || len(got.Page.Items) != 1 {
		t.Fatalf("page=%+v", got.Page)
	}
	track := got.Page.Items[0]
	if track.Song.ID != "22" || track.Song.Hash != "MAIN" || track.Song.Title != "歌曲" ||
		track.Song.AlbumID != "11" || track.Song.AlbumTitle == nil || *track.Song.AlbumTitle != "专辑" {
		t.Errorf("song=%+v", track.Song)
	}
	// 专辑曲目的 summary duration 取 audio_info.duration（已是毫秒），不是 duration_128。
	if track.Song.DurationMS == nil || *track.Song.DurationMS != 265000 {
		t.Errorf("duration_ms=%v，期望 265000", track.Song.DurationMS)
	}
	if track.Song.CoverURL != "https://img/240/a.jpg" || track.Song.Privilege == nil || *track.Song.Privilege != 8 {
		t.Errorf("cover/privilege=%+v", track.Song)
	}
	if len(track.Song.Artists) != 1 || track.Song.Artists[0].ID == nil || *track.Song.Artists[0].ID != 5 {
		t.Errorf("artists=%+v", track.Song.Artists)
	}
	if track.Disc == nil || *track.Disc != 1 || track.Position == nil || *track.Position != 2 ||
		track.HasAccompaniment == nil || !*track.HasAccompaniment ||
		track.AccompanimentCode == nil || *track.AccompanimentCode != 1 {
		t.Errorf("extend=%+v", track)
	}
	if track.Song.HasAccompaniment == nil || !*track.Song.HasAccompaniment {
		t.Errorf("SongSummary 未带伴奏标记: %+v", track.Song)
	}
	if track.Metadata.PaymentType == nil || *track.Metadata.PaymentType != 2 ||
		track.Metadata.OldCopyrightCode == nil || *track.Metadata.OldCopyrightCode != 1 ||
		track.Metadata.OriginalityCode != nil {
		t.Errorf("metadata=%+v", track.Metadata)
	}
	if track.Metadata.Rights == nil ||
		track.Metadata.Rights.CopyrightAttributes == nil ||
		*track.Metadata.Rights.CopyrightAttributes != math.MaxUint64 {
		t.Errorf("rights=%+v", track.Metadata.Rights)
	}
	if track.Metadata.Rights.CoverURL == nil || *track.Metadata.Rights.CoverURL != "https://img/240/o.jpg" {
		t.Errorf("rights cover=%v", track.Metadata.Rights.CoverURL)
	}

	// 1 档 ogg（trans_param）+ 5 档固定资源。
	resources := track.Metadata.Resources
	if len(resources) != 6 {
		t.Fatalf("resources=%d，期望 6", len(resources))
	}
	wantQualities := []string{"ogg_128", "128", "320", "flac", "high", "super"}
	for i, want := range wantQualities {
		if resources[i].Quality != want {
			t.Errorf("resources[%d].quality=%q，期望 %q", i, resources[i].Quality, want)
		}
	}
	r128 := resources[1]
	if r128.Hash == nil || *r128.Hash != "H128" || r128.DurationMS == nil || *r128.DurationMS != 260000 ||
		r128.BitRateBPS == nil || *r128.BitRateBPS != 128000 ||
		r128.Extension == nil || *r128.Extension != "mp3" ||
		r128.Privilege == nil || *r128.Privilege != 7 {
		t.Errorf("128 档=%+v", r128)
	}
	if resources[5].Extension == nil || *resources[5].Extension != "dsd" ||
		resources[5].BitRateBPS == nil || *resources[5].BitRateBPS != 1000000 {
		t.Errorf("super 档=%+v", resources[5])
	}
}

func TestConvertBusinessError(t *testing.T) {
	got, err := Convert([]byte(`{"status":0,"error_code":31000,"data":{"songs":[]}}`), 1, 30)
	if got != nil {
		t.Fatalf("业务失败应返回 nil: %+v", got)
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 31000 {
		t.Fatalf("错误=%v", err)
	}
}

func TestConvertDecodeErrors(t *testing.T) {
	cases := []string{
		`not json`,
		`{"status":1,"error_code":0}`,
		`{"status":"x","error_code":0,"data":{}}`,
	}
	for _, raw := range cases {
		if _, err := Convert([]byte(raw), 1, 30); err == nil {
			t.Errorf("输入 %q 应报解码错误", raw)
		}
	}
}

func TestConvertOverflowFails(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"songs":[{"audio_info":{"duration":18446744073709551616}}]}}`
	if _, err := Convert([]byte(raw), 1, 30); err == nil {
		t.Fatal("数值越界应报错，不能被吞成 nil")
	}
}

func TestConvertMissingTransParamKeepsRights(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"songs":[{"audio_info":{},"trans_param":null}]}}`
	got, err := Convert([]byte(raw), 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got.Page.Items[0].Metadata.Rights == nil {
		t.Fatal("trans_param 缺失时 rights 仍应存在（上游 WireTrans::convert 不失败）")
	}
	if len(got.Page.Items[0].Metadata.Resources) != 5 {
		t.Fatalf("5 档资源应固定生成，得到 %d", len(got.Page.Items[0].Metadata.Resources))
	}
}
