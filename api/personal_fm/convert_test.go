package personal_fm

import (
	"strings"
	"testing"
)

const fixedResponse = `{"status":1,"error_code":0,"data":{"cur_mark":"batch","data_extra":1,"song_list":[{
  "album_audio_id":"55","album_id":"ALB","hash":"MH","songname":"歌","album_name":"",
  "time_length":10,"sizable_cover":"","privilege":8,"songid":9,"singerinfo":[],
  "hash_128":"H128","hash_320":"H320","hash_flac":"HFLAC","hash_ape":"HAPE","hash_other":"HOTHER",
  "bitrate":128,"extname":"mp3",
  "mixsongid":"MIX","author_name":"外部歌手","cur_mark":"songmark",
  "rec_song_info":{"rec_desc":"head","rec_desc2":"detail","similar_desc":"sim","alg_path":"alg","cur_mark":"recmk"},
  "relate_goods":[{"quality":"320","hash":"G320","albumname":"商品专辑","privilege":7,"pay_type":2,"fail_process":1,"status":3,"info":{"filesize":10,"duration":2000,"bitrate":320,"extname":"mp3"}}],
  "climax_start_time":100,"climax_end_time":200,"climax_timelength":100,
  "tracker_info":{"auth":"secret"},
  "trans_param":{"union_cover":"https://img/{size}/r.jpg","cpy_attr0":"5","cid":9},
  "extra_key":{"x":1}
}]}}`

func TestConvertFixedVector(t *testing.T) {
	got, err := Convert([]byte(fixedResponse))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if got.BatchMark != "batch" || len(got.Songs) != 1 {
		t.Fatalf("result=%+v", got)
	}
	if string(got.ProviderExtension["data_extra"]) != "1" {
		t.Errorf("data provider_extension=%v", got.ProviderExtension)
	}
	if len(got.ProviderExtension) != 1 {
		t.Errorf("data 扩展只应保留未映射键: %v", got.ProviderExtension)
	}
	fm := got.Songs[0]
	if fm.ID != "MIX" || fm.Hash != "MH" || fm.Title != "歌" || fm.AlbumID != "ALB" {
		t.Errorf("summary=%+v", fm.SongSummary)
	}
	if fm.AlbumTitle == nil || *fm.AlbumTitle != "商品专辑" {
		t.Errorf("album_title 应回退 relate_goods: %v", fm.AlbumTitle)
	}
	if fm.CoverURL != "https://img/240/r.jpg" {
		t.Errorf("cover 应回退 rights.cover: %q", fm.CoverURL)
	}
	if len(fm.Artists) != 1 || fm.Artists[0].Name != "外部歌手" ||
		len(fm.Metadata.Artists) != 1 || fm.Metadata.Artists[0].Name != "外部歌手" {
		t.Errorf("artists 应回退 author_name: %+v / %+v", fm.Artists, fm.Metadata.Artists)
	}
	// recommend.Song 的 6 档 + relate_goods 1 档。
	if len(fm.Metadata.Resources) != 7 {
		t.Fatalf("resources=%d，期望 7", len(fm.Metadata.Resources))
	}
	good := fm.Metadata.Resources[6]
	if good.Quality != "320" || good.Hash == nil || *good.Hash != "G320" ||
		good.BitRateBPS == nil || *good.BitRateBPS != 320000 ||
		good.Privilege == nil || *good.Privilege != 7 ||
		good.PaymentType == nil || *good.PaymentType != 2 ||
		good.FailureCode == nil || *good.FailureCode != 1 ||
		good.DownloadStatus == nil || *good.DownloadStatus != 3 ||
		good.Extension == nil || *good.Extension != "mp3" {
		t.Errorf("relate good=%+v", good)
	}
	if len(fm.Metadata.RelatedGoodsExtension) == 0 {
		t.Error("related_goods_extension 不应为空")
	}
	if fm.Metadata.Recommendation.Headline != "head" || fm.Metadata.Recommendation.Detail != "detail" {
		t.Errorf("recommendation=%+v", fm.Metadata.Recommendation)
	}
	if fm.PersonalFm.Mark != "recmk" || fm.PersonalFm.Similarity != "sim" ||
		fm.PersonalFm.Algorithm != "alg" ||
		fm.PersonalFm.ClimaxStartMS == nil || *fm.PersonalFm.ClimaxStartMS != 100 ||
		fm.PersonalFm.ClimaxEndMS == nil || *fm.PersonalFm.ClimaxEndMS != 200 ||
		fm.PersonalFm.ClimaxDurationMS == nil || *fm.PersonalFm.ClimaxDurationMS != 100 {
		t.Errorf("personal_fm=%+v", fm.PersonalFm)
	}
	// provider_extension：未映射 extra_key 与残留 trans_param.cid 保留，
	// tracker auth / rec 描述 / union_cover 不得出现。
	ext := string(fm.Metadata.ProviderExtension)
	if !strings.Contains(ext, "extra_key") || !strings.Contains(ext, "cid") {
		t.Errorf("provider_extension 缺少未映射键: %s", ext)
	}
	for _, secret := range []string{"auth", "rec_desc", "union_cover", "songname"} {
		if strings.Contains(ext, secret) {
			t.Errorf("provider_extension 不应含 %q: %s", secret, ext)
		}
	}
}

func TestConvertMarkFallbackAndEmpty(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"cur_mark":"batch","song_list":[{"hash":"H","rec_song_info":{},"cur_mark":"songmark"}]}}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got.Songs[0].PersonalFm.Mark != "songmark" || got.Songs[0].ID != "H" {
		t.Errorf("mark/id 回退失败: %+v", got.Songs[0])
	}
}

func TestConvertErrors(t *testing.T) {
	for _, raw := range []string{
		`{"status":0,"error_code":20018,"data":{}}`,
		`x`,
		`{"status":1,"error_code":0,"data":{"song_list":[{"singerinfo":[{"name":{}}]}]}}`,
	} {
		if _, err := Convert([]byte(raw)); err == nil {
			t.Errorf("输入 %q 应报错", raw)
		}
	}
}
