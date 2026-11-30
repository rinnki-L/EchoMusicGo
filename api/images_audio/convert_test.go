package images_audio

import (
	"errors"
	"testing"

	"probe/apierr"
)

func TestConvertGroupsAndURLs(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[
		[{"author_id":"42","author_name":"A","is_publish":"1","res_hash":"H",
		  "avatar":"http://cdn.example/avatar.png",
		  "sizable_avatar":"http://cdn.example/avatar{size}.png",
		  "audio_publish_date":"2020-01-01",
		  "imgs":{"live":[{"id":"1","file_hash":"F","sizable_portrait":" http://cdn.example/p{size}.jpg "},
		                    {"id":"2","sizable_portrait":"ftp://cdn.example/x.jpg"}],
		           "studio":null,"weird":"oops"}}],
		[]]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[0]) != 1 || len(got[1]) != 0 {
		t.Fatalf("分组=%+v", got)
	}
	artist := got[0][0]
	if artist.ArtistID == nil || *artist.ArtistID != "42" {
		t.Errorf("artist_id=%v", artist.ArtistID)
	}
	if artist.PublishStatus == nil || *artist.PublishStatus != 1 {
		t.Errorf("publish_status=%v", artist.PublishStatus)
	}
	if artist.AvatarURL == nil || *artist.AvatarURL != "https://cdn.example/avatar{size}.png" {
		t.Errorf("avatar_url=%v", artist.AvatarURL)
	}
	live := artist.Images["live"]
	if len(live) != 2 {
		t.Fatalf("live 图片=%+v", live)
	}
	if live[0].URL == nil || *live[0].URL != "https://cdn.example/p{size}.jpg" {
		t.Errorf("portrait url=%v", live[0].URL)
	}
	if live[1].URL != nil {
		t.Errorf("ftp 应被拒绝: %v", *live[1].URL)
	}
	if studio, ok := artist.Images["studio"]; !ok || len(studio) != 0 {
		t.Errorf("null 分类应为空列表: %v", artist.Images)
	}
	if _, ok := artist.Images["weird"]; !ok {
		t.Errorf("坏值分类仍应保留空列表: %v", artist.Images)
	}
}

func TestConvertNullAndMissingData(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0}`,
	} {
		got, err := Convert([]byte(raw))
		if err != nil {
			t.Errorf("%s: %v", raw, err)
			continue
		}
		if got == nil || len(got) != 0 {
			t.Errorf("%s: 期望空 slice，得到 %+v", raw, got)
		}
	}
}

func TestConvertBusinessAndDecodeFailures(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":9}`))
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 9 {
		t.Fatalf("业务错误=%+v", err)
	}
	for _, raw := range []string{
		`{"status":0,"error_code":0}`, // 失败态但 code 0
		`{"status":1,"error_code":0,"data":[[{"is_publish":9223372036854775808}]]}`, // i64 溢出
	} {
		if _, err := Convert([]byte(raw)); err == nil {
			t.Errorf("应解码/业务失败: %s", raw)
		}
	}
}

func TestConvertMalformedImgsIsNotFatal(t *testing.T) {
	// 上游 optional_map：非对象 → 空 map，绝不连坐整行。
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":[[{"imgs":[]}]]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0]) != 1 || len(got[0][0].Images) != 0 {
		t.Fatalf("非对象 imgs 应为空 map: %+v", got)
	}
}

func TestConvertNumericAuthorIDKeepsText(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":[[{"author_id":7,"author_name":null}]]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0]) != 1 {
		t.Fatalf("groups=%+v", got)
	}
	if got[0][0].ArtistID == nil || *got[0][0].ArtistID != "7" {
		t.Fatalf("数字 author_id 应按文本保留: %v", got[0][0].ArtistID)
	}
	if got[0][0].Name != nil {
		t.Fatalf("null author_name 应为 nil: %v", *got[0][0].Name)
	}
}
