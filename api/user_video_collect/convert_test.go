package user_video_collect

import (
	"testing"

	"probe/apierr"
)

// 防的回归：收藏列表的 video_id 回退、provider 覆盖艺人、封面占位替换、
// 关联歌曲/清晰度映射在重构 convert 时被改坏。
func TestConvertMapsRowsAndFallbacks(t *testing.T) {
	raw := []byte(`{
		"status":1,"error_code":0,
		"data":{"ctotal":2,"ver":5,"info":[
			{"video_id":100,"video_id_before":99,"video_name":"MV A","provider":"KuGou",
			 "hdpic":"https://img.example/{size}.jpg","ld_hash":"ld","hd_hash":"hd",
			 "mkv_qhd_hash":"mq","mv_hash":"mv","ld_filesize":11,"hd_filesize":33,
			 "is_publish":1,"is_short":0,"user_id":7,"user_pic":"https://img/u.jpg",
			 "collect_time":1710000000,"remark":"r","intro":"i",
			 "relate_song":{"id":"song-9","relate_songs":[{"album_audio_id":55,
			   "audio_info_hash":"hash","author_name":"歌手","song_name":"歌名",
			   "song_cover":"https://img/cover.jpg","is_original_song":1,"is_vip":0,
			   "privilege":10,"like_rate":8,"start_position":12}]}},
			{"video_id_before":88,"video_name":"MV B",
			 "relate_song":{"relate_songs":[{"author_name":"另一位"}]}}
		]}}
	}`)
	page, err := Convert(raw, 2, 20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page.Page == nil || *page.Page.Page != 2 || page.Page.PageSize == nil || *page.Page.PageSize != 20 ||
		page.Page.Total == nil || *page.Page.Total != 2 || page.Revision == nil || *page.Revision != 5 {
		t.Fatalf("page=%+v rev=%v", page.Page, page.Revision)
	}
	if len(page.Page.Items) != 2 {
		t.Fatalf("items=%d", len(page.Page.Items))
	}
	a := page.Page.Items[0]
	if a.ID == nil || *a.ID != 100 || a.PreviousID == nil || *a.PreviousID != 99 {
		t.Errorf("id/previous=%v/%v", a.ID, a.PreviousID)
	}
	if a.Artist != "KuGou" {
		t.Errorf("provider 应覆盖艺人: %q", a.Artist)
	}
	if a.CoverURL != "https://img.example/400.jpg" {
		t.Errorf("cover=%q", a.CoverURL)
	}
	if len(a.Variants) != 8 || a.Variants[0].Quality != "ld" || a.Variants[7].Quality != "mv" ||
		a.Variants[0].Hash == nil || *a.Variants[0].Hash != "ld" || a.Variants[0].SizeBytes == nil || *a.Variants[0].SizeBytes != 11 {
		t.Errorf("variants=%+v", a.Variants)
	}
	if a.RelatedSong == nil || a.RelatedSong.AlbumAudioID == nil || *a.RelatedSong.AlbumAudioID != 55 ||
		a.RelatedSong.Name == nil || *a.RelatedSong.Name != "歌名" || a.RelatedSong.Artist == nil || *a.RelatedSong.Artist != "歌手" {
		t.Errorf("related=%+v", a.RelatedSong)
	}
	if a.RelateSongID == nil || *a.RelateSongID != "song-9" || a.Remark != "r" || a.Intro != "i" {
		t.Errorf("relate id/remark/intro=%v/%q/%q", a.RelateSongID, a.Remark, a.Intro)
	}

	b := page.Page.Items[1]
	if b.ID == nil || *b.ID != 88 {
		t.Errorf("video_id 缺失应回退 previous: %v", b.ID)
	}
	if b.Artist != "另一位" || b.CoverURL != "" {
		t.Errorf("row2=%+v", b)
	}
	if b.RelatedSong == nil || b.RelatedSong.Artist == nil || *b.RelatedSong.Artist != "另一位" {
		t.Errorf("row2 related=%+v", b.RelatedSong)
	}
}

// 防的回归：20017 被当成普通业务失败，登录过期时界面提示错误。
func TestConvertAuthentication(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":20017,"data":{}}`), 1, 20)
	e, ok := err.(*apierr.ApiError)
	if !ok || e.Kind != apierr.KindAuthentication || e.Code == nil || *e.Code != 20017 {
		t.Fatalf("err=%v", err)
	}
}

// 防的回归：服务端 status/error_code 失败被吞成空列表。
func TestConvertBusinessFailure(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":30500,"data":{}}`), 1, 20)
	e, ok := err.(*apierr.ApiError)
	if !ok || e.Kind != apierr.KindBusiness || e.Code == nil || *e.Code != 30500 {
		t.Fatalf("err=%v", err)
	}
}
