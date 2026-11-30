package album_dycover

import (
	"errors"
	"testing"

	"probe/apierr"
)

func TestConvertMergesAndFiltersURLs(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"base":{"album_id":77},
		"dycover":{"h264_url":"https://cdn.example/cover.mp4",
		"h264_backup_url":["https://cdn.example/backup.mp4","https://cdn.example/cover.mp4","",
		"ftp://cdn.example/x","http://cdn.example/plain","not a url"]}}]}`)
	got, err := Convert(raw, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("应返回动态封面")
	}
	if got.AlbumID != "77" {
		t.Errorf("album_id=%q，期望 base.album_id=77", got.AlbumID)
	}
	want := []string{
		"https://cdn.example/cover.mp4",
		"https://cdn.example/backup.mp4",
		"http://cdn.example/plain",
	}
	if len(got.URLs) != len(want) {
		t.Fatalf("urls=%v，期望 %v", got.URLs, want)
	}
	for i := range want {
		if got.URLs[i] != want[i] {
			t.Fatalf("urls=%v，期望 %v", got.URLs, want)
		}
	}
}

func TestConvertFallsBackToQueryAlbumID(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"dycover":{"h264_url":"https://a.example/x"}}]}`)
	got, err := Convert(raw, 42)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.AlbumID != "42" {
		t.Fatalf("回退失败: %+v", got)
	}
}

func TestConvertEmptyOrMissingDycover(t *testing.T) {
	cases := map[string]string{
		"空 data":    `{"status":1,"error_code":0,"data":[]}`,
		"data 缺省":   `{"status":1,"error_code":0}`,
		"无 dycover": `{"status":1,"error_code":0,"data":[{"base":{"album_id":3}}]}`,
		"全非法 URL":   `{"status":1,"error_code":0,"data":[{"dycover":{"h264_url":"ftp://x","h264_backup_url":[""]}}]}`,
	}
	for name, raw := range cases {
		got, err := Convert([]byte(raw), 1)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got != nil {
			t.Errorf("%s: 期望 nil，得到 %+v", name, got)
		}
	}
}

func TestConvertBusinessFailure(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":5,"data":[]}`), 1)
	if err == nil {
		t.Fatal("status!=1 应报业务错误")
	}
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) {
		t.Fatalf("错误类型=%T", err)
	}
	if apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 5 {
		t.Fatalf("错误=%+v", apiErr)
	}
	if got := apiErr.Error(); got != "business(5): 请求失败" {
		t.Errorf("错误文本=%q", got)
	}
}

func TestConvertRejectsBadEnvelope(t *testing.T) {
	cases := []string{
		`{"error_code":0,"data":[]}`,                 // 缺 status
		`{"status":"x","error_code":0}`,              // status 非数字
		`{"status":1,"data":[]}`,                     // 缺 error_code
		`{"status":1,"error_code":0,"data":{"a":1}}`, // data 非空对象不是列表
	}
	for _, raw := range cases {
		if _, err := Convert([]byte(raw), 1); err == nil {
			t.Errorf("应解码失败: %s", raw)
		}
	}
}

func TestConvertOverflowAlbumIDFallsBack(t *testing.T) {
	// Option<u64> 读不懂 → None，回退入参 albumID（不连坐整行）。
	raw := []byte(`{"status":1,"error_code":0,"data":[{"base":{"album_id":18446744073709551616},
		"dycover":{"h264_url":"https://a.example/x"}}]}`)
	got, err := Convert(raw, 8)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.AlbumID != "8" {
		t.Fatalf("got=%+v", got)
	}
}

func TestConvertStringAlbumIDFallsBack(t *testing.T) {
	// serde Option<u64> 不接受字符串数字 → None，回退入参。
	raw := []byte(`{"status":1,"error_code":0,"data":[{"base":{"album_id":"77"},
		"dycover":{"h264_url":"https://a.example/x"}}]}`)
	got, err := Convert(raw, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.AlbumID != "5" {
		t.Fatalf("got=%+v", got)
	}
}

func TestConvertBadBackupDoesNotDropPrimary(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"dycover":{"h264_url":"https://a.example/x","h264_backup_url":{"oops":1}}}]}`)
	got, err := Convert(raw, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got.URLs) != 1 || got.URLs[0] != "https://a.example/x" {
		t.Fatalf("主 URL 丢失: %+v", got)
	}
}
