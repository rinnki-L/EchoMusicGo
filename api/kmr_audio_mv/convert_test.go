package kmr_audio_mv

import (
	"testing"
)

func TestConvertNestedListAndEligibility(t *testing.T) {
	raw := []byte(`{
      "status":1,"error_code":0,
      "data":[[
        {"is_publish":1,"is_ugc":0,"is_short":0,"is_other":0,"__status":1,
         "video_id":"1","album_audio_id":"10","mv_name":"合格MV","singer":"歌手","hdpic":"https://i/{size}/c.jpg",
         "desc":"介绍","publish_time":"2021","duration":"317400","play_times":"9","collection_total":"2","download_total":"1",
         "is_recommend":1,"remark":"版",
         "authors":[{"author_id":3,"author_name":"A","sizable_avatar":"https://i/{size}/a.jpg"}],
         "tags":[{"tag_id":4,"tag_name":"流行"}],
         "h264":{"fhd_hash":"H264FHD","fhd_width":"1920"},
         "h265":{"hd_hash":"H265HD"},
         "mkv":{"ld_hash":"MKVLD"},
         "extra":"keep"},
        {"is_publish":1,"is_ugc":1,"is_short":4,"is_other":0,"__status":1,"video_id":"2","mv_name":"UGC"},
        {"is_publish":1,"is_ugc":0,"is_short":0,"is_other":1,"__status":0,"video_id":"3","mv_name":"其他"}
      ]]
    }`)
	videos, err := Convert(raw)
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if len(videos) != 3 {
		t.Fatalf("视频数=%d", len(videos))
	}
	first := videos[0]
	if first.Title != "合格MV" || first.CoverURL != "https://i/240/c.jpg" || first.DurationMS == nil || *first.DurationMS != 317400 {
		t.Errorf("first=%+v", first)
	}
	if first.AudioFallbackEligible == nil || !*first.AudioFallbackEligible {
		t.Errorf("first eligible 应为 true: %v", first.AudioFallbackEligible)
	}
	facts := first.AudioFallbackFacts
	if facts == nil || facts.PublishedCode == nil || *facts.PublishedCode != 1 || facts.StatusCode == nil || *facts.StatusCode != 1 {
		t.Errorf("facts=%+v", facts)
	}
	if len(first.Sources) != 3 {
		t.Errorf("sources=%+v", first.Sources)
	}
	if len(first.Tags) != 1 || first.Tags[0].TagName != "流行" {
		t.Errorf("tags=%+v", first.Tags)
	}
	if _, ok := first.Extension["extra"]; !ok {
		t.Errorf("扩展键未保留")
	}
	// 第二条：ugc=1 → eligible false，facts 保留 ugc/short 码。
	if videos[1].AudioFallbackEligible == nil || *videos[1].AudioFallbackEligible {
		t.Errorf("ugc 行 eligible 应为 false")
	}
	if videos[1].AudioFallbackFacts.UgcCode == nil || *videos[1].AudioFallbackFacts.UgcCode != 1 ||
		videos[1].AudioFallbackFacts.ShortCode == nil || *videos[1].AudioFallbackFacts.ShortCode != 4 {
		t.Errorf("ugc facts=%+v", videos[1].AudioFallbackFacts)
	}
	// 第三条：other=1 且 __status=0 → eligible false。
	if videos[2].AudioFallbackEligible == nil || *videos[2].AudioFallbackEligible {
		t.Errorf("other 行 eligible 应为 false")
	}
}

func TestConvertFlatArrayAndMissingFacts(t *testing.T) {
	// 扁平数组（数组套对象）也接受；缺 is_* → eligible nil，facts 非 nil。
	raw := []byte(`{"status":1,"error_code":0,"data":[{"video_id":"9","mv_name":"缺事实"}]}`)
	videos, err := Convert(raw)
	if err != nil || len(videos) != 1 {
		t.Fatalf("videos=%v err=%v", videos, err)
	}
	if videos[0].AudioFallbackEligible != nil {
		t.Errorf("缺 is_* 时 eligible 应 nil")
	}
	if videos[0].AudioFallbackFacts == nil {
		t.Errorf("facts 应始终非 nil")
	}
}

func TestConvertErrorsAndEmpty(t *testing.T) {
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
	for _, raw := range []string{
		`{"status":2,"error_code":35002,"data":[]}`,
		`{"status":1,"error_code":0,"data":"x"}`,
		`{"status":1,"error_code":0,"data":[1]}`,
	} {
		if _, err := Convert([]byte(raw)); err == nil {
			t.Fatalf("raw=%s 期望错误", raw)
		}
	}
}
