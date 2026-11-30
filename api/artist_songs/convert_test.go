package artist_songs

import (
	"math"
	"testing"
)

const fixedResponse = `{
  "status": 1,
  "error_code": 0,
  "data": {
    "total": 1,
    "songs": [{
      "album_audio_id": "",
      "audio_name": "歌曲",
      "album_id": "ALB",
      "authors": [
        {"author_id": 1, "author_name": "外层", "base": {"author_id": 2, "author_name": "内层"}},
        {"author_id": 3, "author_name": "", "base": {}},
        {"author_id": 4, "author_name": "", "base": {"author_name": "备用"}}
      ],
      "audio_info": {
        "hash": "FALLBACK", "hash_320": "H320", "hash_flac": "HFLAC",
        "hash_high": "HHIGH", "hash_super": "HSUPER",
        "extname": "mp3", "extname_super": "dsd",
        "timelength": 265000, "timelength_320": 266000, "timelength_flac": 267000,
        "timelength_high": 268000, "timelength_super": 269000,
        "filesize": 1000, "bitrate": 128, "bitrate_flac": 900,
        "bitrate_high": 256, "bitrate_super": 1000
      },
      "album_info": {"album_name": "专辑", "cover": "https://img/{size}/a.jpg"},
      "copyright": {"old_cpy": 9, "trans_param_departed": {
        "union_cover": "https://img/{size}/rights.jpg",
        "ogg_128_hash": "OGG128", "ogg_128_filesize": 10,
        "cpy_attr0": "18446744073709551615",
        "is_original": 6
      }},
      "goods_info": {"audio_pay_type": 3},
      "extra": {"is_original": 2},
      "privilege_download": {
        "privilege": null, "privilege_128": 7, "privilege_320": 6,
        "privilege_flac": 5, "privilege_high": 4, "privilege_super": 3,
        "fail_process_128": 8
      }
    }]
  }
}`

func TestConvertFixedVector(t *testing.T) {
	got, err := Convert([]byte(fixedResponse), 1, 100)
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if got.Total == nil || *got.Total != 1 || len(got.Items) != 1 {
		t.Fatalf("page=%+v", got)
	}
	song := got.Items[0]
	// album_audio_id 为空时回退到 hash。
	if song.ID != "FALLBACK" || song.Hash != "FALLBACK" || song.Title != "歌曲" || song.AlbumID != "ALB" {
		t.Errorf("summary=%+v", song.SongSummary)
	}
	// base.author_name 优先；name 为空跳过；base.author_name 回退。
	if len(song.Artists) != 2 ||
		song.Artists[0].ID == nil || *song.Artists[0].ID != 2 || song.Artists[0].Name != "内层" ||
		song.Artists[1].ID == nil || *song.Artists[1].ID != 4 || song.Artists[1].Name != "备用" {
		t.Errorf("artists=%+v", song.Artists)
	}
	if song.CoverURL != "https://img/240/rights.jpg" {
		t.Errorf("rights.cover 应优先: %q", song.CoverURL)
	}
	if song.Privilege == nil || *song.Privilege != 7 {
		t.Errorf("privilege 应回退 privilege_128: %v", song.Privilege)
	}
	// extra.is_original 优先于 trans_param.is_original。
	if song.Metadata.OriginalityCode == nil || *song.Metadata.OriginalityCode != 2 {
		t.Errorf("originality=%v", song.Metadata.OriginalityCode)
	}
	if song.Metadata.PaymentType == nil || *song.Metadata.PaymentType != 3 ||
		song.Metadata.FailureCode == nil || *song.Metadata.FailureCode != 8 ||
		song.Metadata.OldCopyrightCode == nil || *song.Metadata.OldCopyrightCode != 9 {
		t.Errorf("metadata=%+v", song.Metadata)
	}
	if song.Metadata.Rights == nil || song.Metadata.Rights.CopyrightAttributes == nil ||
		*song.Metadata.Rights.CopyrightAttributes != math.MaxUint64 {
		t.Errorf("rights=%+v", song.Metadata.Rights)
	}
	if len(song.Metadata.Resources) != 6 {
		t.Fatalf("resources=%d，期望 1 ogg + 5 档", len(song.Metadata.Resources))
	}
	want := []string{"ogg_128", "128", "320", "flac", "high", "super"}
	for i, quality := range want {
		if song.Metadata.Resources[i].Quality != quality {
			t.Errorf("resources[%d]=%q，期望 %q", i, song.Metadata.Resources[i].Quality, quality)
		}
	}
	r128 := song.Metadata.Resources[1]
	if r128.Hash == nil || *r128.Hash != "FALLBACK" ||
		r128.DurationMS == nil || *r128.DurationMS != 265000 ||
		r128.BitRateBPS == nil || *r128.BitRateBPS != 128000 ||
		r128.Extension == nil || *r128.Extension != "mp3" ||
		r128.Privilege == nil || *r128.Privilege != 7 ||
		r128.FailureCode == nil || *r128.FailureCode != 8 {
		t.Errorf("128 档=%+v", r128)
	}
}

func TestConvertBusinessAndDecodeErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":20010,"data":{"songs":[]}}`), 1, 100); err == nil {
		t.Fatal("业务失败应报错")
	}
	for _, raw := range []string{`x`, `{"status":1,"error_code":0}`, `{"status":1,"error_code":0,"data":{"songs":[{"audio_info":{"timelength":18446744073709551616}}]}}`} {
		if _, err := Convert([]byte(raw), 1, 100); err == nil {
			t.Errorf("输入 %q 应报错", raw)
		}
	}
}

func TestConvertMissingTransParam(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"songs":[{"audio_info":{}}]}}`), 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got.Items[0].Metadata.Rights == nil {
		t.Fatal("rights 不应为 nil")
	}
	if got.Items[0].CoverURL != "" {
		t.Errorf("无封面时应为空: %q", got.Items[0].CoverURL)
	}
	if len(got.Items[0].Metadata.Resources) != 5 {
		t.Errorf("固定 5 档资源，得到 %d", len(got.Items[0].Metadata.Resources))
	}
}
