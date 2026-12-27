package images_audio

import (
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[
		[{"author_id":"a1","author_name":"歌手","is_publish":1,"res_hash":"rh","avatar":"av",
		  "sizable_avatar":"http://img.example/{size}.jpg","audio_publish_date":"2024-01-01",
		  "imgs":{"1":[{"id":"p1","file_hash":"fh","sizable_portrait":"http://p.example/1.jpg",
		                "filename":"f.jpg","publish_time":"t","source":2}],
		          "2":null}}],
		[]
	]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[0]) != 1 || len(got[1]) != 0 {
		t.Fatalf("分组/空组不符: %+v", got)
	}
	a := got[0][0]
	if a.ArtistID == nil || *a.ArtistID != "a1" || a.Name == nil || *a.Name != "歌手" ||
		a.PublishStatus == nil || *a.PublishStatus != 1 || a.ResourceHash == nil || *a.ResourceHash != "rh" {
		t.Fatalf("歌手字段不符: %+v", a)
	}
	if a.AvatarURL == nil || *a.AvatarURL != "https://img.example/{size}.jpg" {
		t.Fatalf("avatar_url=http:// 应改 https: %v", a.AvatarURL)
	}
	p1 := a.Images["1"]
	if len(p1) != 1 || p1[0].URL == nil || *p1[0].URL != "https://p.example/1.jpg" ||
		p1[0].ID == nil || *p1[0].ID != "p1" || p1[0].Source == nil || *p1[0].Source != 2 {
		t.Fatalf("portrait 不符: %+v", p1)
	}
	// null 类别保留为空列表。
	if v, ok := a.Images["2"]; !ok || len(v) != 0 {
		t.Fatalf("null 类别应保留空列表: %v %v", v, ok)
	}
}

func TestConvertBusinessStatus(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":35005,"data":[]}`))
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 35005 {
		t.Fatalf("应 business(35005)，得 %v", err)
	}
}

// status==1 时即使 error_code 非零也成功（与 success() 不同）。
func TestConvertStatusOneIgnoresErrorCode(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":999,"data":[]}`))
	if err != nil || len(got) != 0 {
		t.Fatalf("status==1 应成功: %v %v", got, err)
	}
}

func TestConvertEmptyAndDecodeFail(t *testing.T) {
	if got, err := Convert([]byte(`{"status":1,"error_code":0,"data":null}`)); err != nil || len(got) != 0 {
		t.Fatalf("null data: %v %v", got, err)
	}
	if _, err := Convert([]byte("not json")); err == nil {
		t.Fatal("坏 JSON 应报解码错误")
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":7,"data":"x"}`)); err == nil {
		t.Fatal("信封可还原业务码时应报业务错误")
	}
}

func TestConvertImagesNonArrayEmpty(t *testing.T) {
	// 类别值非数组（对象/数字）→ 空列表（对齐 Option<Vec> from_value 失败 → 空）。
	raw := []byte(`{"status":1,"error_code":0,"data":[[{"imgs":{"x":123,"y":{"a":1},"z":[{"id":"p","file_hash":"fh"}]}}]]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	imgs := got[0][0].Images
	if len(imgs["x"]) != 0 || len(imgs["y"]) != 0 {
		t.Fatalf("非数组类别应空: %v", imgs)
	}
	// 正常数组逐项解码（字段缺失/坏值按 optional 落 nil，不连坐）。
	if len(imgs["z"]) != 1 || imgs["z"][0].ID == nil || *imgs["z"][0].ID != "p" {
		t.Fatalf("正常数组应解码: %v", imgs["z"])
	}
}

func TestImageURL(t *testing.T) {
	httpURL := "http://a.example/x.jpg"
	if got := imageURL(&httpURL); got == nil || *got != "https://a.example/x.jpg" {
		t.Fatalf("http→https: %v", got)
	}
	bad := "ftp://a.example/x.jpg"
	if imageURL(&bad) != nil {
		t.Fatal("非 https 应 nil")
	}
	empty := "  "
	if imageURL(&empty) != nil {
		t.Fatal("空串应 nil")
	}
	if imageURL(nil) != nil {
		t.Fatal("nil 应 nil")
	}
}
