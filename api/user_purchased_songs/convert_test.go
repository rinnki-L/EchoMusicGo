package user_purchased_songs

import (
	"testing"
)

const purchaseRaw = `{
  "status":1,"error_code":0,
  "data":{"total":7,"goods":[{
    "album_audio_id":123,"album_id":456,"hash":"rowhash","songname":"晴天",
    "album_cover":"https://img/{size}/a.jpg","author_name":"周杰伦","author_avatar":"https://img/{size}/s.jpg",
    "purchase_future":9,
    "audio_info":{
      "hash_high":"","hash_flac":"fh","hash_320":"h320","hash_128":"h128",
      "filesize_flac":1024,"filesize_320":512,"privilege_flac":1,"privilege_320":0,
      "bitrate":128,"pay_type":1,"old_cpy":2,"fail_process":0,
      "name":"file.flac","album_name":"叶惠美","album_id":456,"duration":269000,
      "trans_param":{"language":"国语","provider_future":11},
      "audio_future":true
    }
  }]}
}`

func TestConvertPurchasedSong(t *testing.T) {
	page, err := Convert([]byte(purchaseRaw), 1, 20)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if page.Total == nil || *page.Total != 7 || len(page.Items) != 1 {
		t.Fatalf("分页不符: %+v", page)
	}
	s := page.Items[0]
	if s.ID != "123" || s.Title != "晴天" || s.Hash != "fh" {
		t.Fatalf("歌曲身份不符: %+v", s.SongSummary)
	}
	if s.CoverURL != "https://img/400/a.jpg" {
		t.Fatalf("封面 size 应替换成 400: %q", s.CoverURL)
	}
	if len(s.Artists) != 1 || s.Artists[0].Name != "周杰伦" {
		t.Fatalf("歌手不符: %+v", s.Artists)
	}
	if s.AlbumID != "456" || s.AlbumTitle == nil || *s.AlbumTitle != "叶惠美" {
		t.Fatalf("专辑不符: %+v", s.SongSummary)
	}
	if s.Privilege == nil || *s.Privilege != 1 {
		t.Fatalf("privilege 回退不符: %+v", s.Privilege)
	}
	if s.Metadata.SourceFileName != "file.flac" || s.Metadata.Language == nil || *s.Metadata.Language != "国语" {
		t.Fatalf("metadata 不符: %+v", s.Metadata)
	}
	if len(s.Metadata.Artists) != 1 || s.Metadata.Artists[0].AvatarURL == nil {
		t.Fatalf("歌手详情不符: %+v", s.Metadata.Artists)
	}
	// flac/320 两档（high 全空跳过），128 档的 bit_rate 乘 1000。
	if len(s.Metadata.Resources) < 2 {
		t.Fatalf("音质档过少: %+v", s.Metadata.Resources)
	}
	found128 := false
	for _, r := range s.Metadata.Resources {
		if r.Quality == "128" {
			found128 = true
			if r.BitRateBPS == nil || *r.BitRateBPS != 128000 {
				t.Fatalf("128 档 bit_rate 不符: %+v", r)
			}
		}
	}
	if !found128 {
		t.Fatal("缺少 128 档")
	}
	if _, ok := s.Metadata.ProviderExtension["purchase"]; !ok {
		t.Fatal("缺少 purchase 扩展")
	}
}

func TestConvertAuthenticationError(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":20017,"data":{}}`), 1, 20); err == nil {
		t.Fatal("20017 应映射为认证错误")
	}
}

func TestConvertBusinessAndSparse(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":35005,"data":{}}`), 1, 20); err == nil {
		t.Fatal("业务错误应报错")
	}
	sparse := `{"status":1,"error_code":0,"data":{"goods":[{"songname":"A"},{"album_audio_id":0,"hash":"x","audio_info":{"trans_param":null}}]}}`
	got, err := Convert([]byte(sparse), 2, 30)
	if err != nil {
		t.Fatalf("稀疏响应不应失败: %v", err)
	}
	if len(got.Items) != 2 || got.Items[0].ID != "" || got.Items[0].Hash != "" {
		t.Fatalf("稀疏字段不符: %+v", got.Items)
	}
	if got.Items[1].ID != "" {
		t.Fatalf("album_audio_id=0 应转空串: %q", got.Items[1].ID)
	}
}
