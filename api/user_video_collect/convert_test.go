package user_video_collect

import (
	"testing"

	"probe/apierr"
)

func TestConvertFixedVector(t *testing.T) {
	raw := []byte(`{
      "status":1,"error_code":0,
      "data":{
        "ctotal":"42","ver":"7",
        "info":[{
          "video_id":"100","video_id_before":"99","video_name":"收藏MV","remark":"版","intro":"介",
          "provider":"酷狗","timelength":"200000","picsize":"1024","hdpic":"https://i/{size}/c.jpg",
          "ld_hash":"LD","hd_hash":"HD","mv_hash":"MVH",
          "ld_filesize":"10","hd_filesize":"20",
          "is_publish":1,"is_short":0,"user_id":5,"user_pic":"https://i/{size}/u.jpg","collect_time":"1700000000",
          "relate_song":{"id":"R1","relate_songs":[
             {"album_audio_id":"555","audio_info_hash":"AH","author_name":"关联歌手","song_name":"关联歌",
              "song_cover":"https://i/{size}/s.jpg","is_original_song":1,"is_vip":0,"privilege":8,
              "like_rate":"3","start_position":"1000","label_list":[{"x":1}],"relate_extra":"rv"}
          ],"relate_extra2":"r2"},
          "row_extra":"ok"
        }]
      }
    }`)
	page, apiErr := Convert(raw, 2, 30)
	if apiErr != nil {
		t.Fatalf("Convert 意外错误: %v", apiErr)
	}
	if page.Revision == nil || *page.Revision != 7 {
		t.Errorf("revision=%v", page.Revision)
	}
	if page.Page.Total == nil || *page.Page.Total != 42 || page.Page.Page == nil || *page.Page.Page != 2 ||
		page.Page.PageSize == nil || *page.Page.PageSize != 30 {
		t.Errorf("page meta=%+v", page.Page)
	}
	if len(page.Page.Items) != 1 {
		t.Fatalf("items=%d", len(page.Page.Items))
	}
	item := page.Page.Items[0]
	if item.ID == nil || *item.ID != 100 || item.PreviousID == nil || *item.PreviousID != 99 {
		t.Errorf("id/prev=%v/%v", item.ID, item.PreviousID)
	}
	if item.Title != "收藏MV" || item.Artist != "酷狗" || item.CoverURL != "https://i/400/c.jpg" {
		t.Errorf("title/artist/cover=%q/%q/%q", item.Title, item.Artist, item.CoverURL)
	}
	if item.AuthorAvatarURL == nil || *item.AuthorAvatarURL != "https://i/240/u.jpg" {
		t.Errorf("authorAvatar=%v", item.AuthorAvatarURL)
	}
	if item.RelateSongID == nil || *item.RelateSongID != "R1" {
		t.Errorf("relate_song_id=%v", item.RelateSongID)
	}
	if item.RelatedSong == nil {
		t.Fatal("related_song 丢失")
	}
	rs := item.RelatedSong
	if rs.AlbumAudioID == nil || *rs.AlbumAudioID != 555 || rs.AudioHash == nil || *rs.AudioHash != "AH" ||
		rs.Name == nil || *rs.Name != "关联歌" || rs.Artist == nil || *rs.Artist != "关联歌手" ||
		rs.CoverURL == nil || *rs.CoverURL != "https://i/240/s.jpg" {
		t.Errorf("related song=%+v", rs)
	}
	if rs.OriginalCode == nil || *rs.OriginalCode != 1 || rs.Privilege == nil || *rs.Privilege != 8 ||
		rs.LikeRate == nil || *rs.LikeRate != 3 || rs.StartPositionMS == nil || *rs.StartPositionMS != 1000 {
		t.Errorf("related 可选=%+v", rs)
	}
	if rs.LabelList == nil || rs.ProviderExtension == nil {
		t.Errorf("related label/provider extension 丢失")
	}
	// variants 恒为 8 档，顺序 ld..mv。
	if len(item.Variants) != 8 || item.Variants[0].Quality != "ld" || item.Variants[7].Quality != "mv" {
		t.Fatalf("variants=%+v", item.Variants)
	}
	if item.Variants[0].Hash == nil || *item.Variants[0].Hash != "LD" || item.Variants[0].SizeBytes == nil || *item.Variants[0].SizeBytes != 10 {
		t.Errorf("variant ld=%+v", item.Variants[0])
	}
	if item.Variants[7].Hash == nil || *item.Variants[7].Hash != "MVH" || item.Variants[7].SizeBytes != nil {
		t.Errorf("variant mv=%+v", item.Variants[7])
	}
	if item.ProviderExtension == nil {
		t.Errorf("provider_extension 丢失")
	}
}

func TestConvertAuthAndErrors(t *testing.T) {
	// 20017 且 status!=1 → 认证错误。
	_, apiErr := Convert([]byte(`{"status":2,"error_code":20017}`), 1, 10)
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication || apiErr.Code == nil || *apiErr.Code != 20017 {
		t.Fatalf("auth err=%v", apiErr)
	}
	// 业务失败。
	_, apiErr = Convert([]byte(`{"status":2,"error_code":35002,"data":{}}`), 1, 10)
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness {
		t.Fatalf("business err=%v", apiErr)
	}
	// 缺 error_code（Envelope 严格）→ decode。
	_, apiErr = Convert([]byte(`{"status":1,"data":{}}`), 1, 10)
	if apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("missing code err=%v", apiErr)
	}
	// data 非对象 → decode。
	_, apiErr = Convert([]byte(`{"status":1,"error_code":0,"data":[]}`), 1, 10)
	if apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("bad data err=%v", apiErr)
	}
}

func TestConvertEmptyInfo(t *testing.T) {
	page, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"ctotal":"0","info":[]}}`), 1, 10)
	if apiErr != nil {
		t.Fatalf("err=%v", apiErr)
	}
	if len(page.Page.Items) != 0 || page.Page.Total == nil || *page.Page.Total != 0 {
		t.Fatalf("page=%+v", page.Page)
	}
}
