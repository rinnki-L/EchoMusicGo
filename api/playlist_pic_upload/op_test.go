package playlist_pic_upload

import (
	"bytes"
	"context"
	"encoding/base64"
	"testing"

	"probe/apierr"
)

func validPNG() []byte {
	b := make([]byte, 33)
	copy(b, []byte("\x89PNG\r\n\x1a\n"))
	copy(b[8:12], []byte{0, 0, 0, 13})
	copy(b[12:16], []byte("IHDR"))
	return b
}

type fakeClient struct {
	png    []byte
	params map[string]string
	raw    []byte
	calls  int
}

func (f *fakeClient) UploadPlaylistPNG(_ context.Context, png []byte, params map[string]string) ([]byte, error) {
	f.calls++
	f.png = append([]byte(nil), png...)
	f.params = params
	return f.raw, nil
}

func TestChecksum(t *testing.T) {
	if _, err := checksum("20240229"); err != nil {
		t.Fatalf("闰年 2/29 应有效: %v", err)
	}
	for _, bad := range []string{"20230229", "20241301", "2024ab01", "2024011", ""} {
		if _, err := checksum(bad); err == nil {
			t.Fatalf("%q 应无效", bad)
		}
	}
	a, _ := checksum("20240101")
	b, _ := checksum("20240101")
	if a != b || len(a) != 32 {
		t.Fatalf("checksum 非确定性: %q %q", a, b)
	}
}

func TestConvert(t *testing.T) {
	got, err := Convert([]byte(`{"IsSuccess":true,"FileName":"abc_1.png"}`))
	if err != nil || got.FileName != "abc_1.png" || got.Reference != "custom/abc_1.png" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if _, err := Convert([]byte(`{"IsSuccess":false}`)); err == nil || err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("IsSuccess=false 应 business: %v", err)
	}
}

func TestExecute(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString(validPNG())
	f := &fakeClient{raw: []byte(`{"IsSuccess":true,"FileName":"f.png"}`)}
	got, err := Execute(context.Background(), f, Query{PngBase64: enc, LocalDate: "20240101"})
	if err != nil || got.Reference != "custom/f.png" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	wantKey, _ := checksum("20240101")
	if f.params["md5"] != wantKey || f.params["type"] != "custom" || f.params["extendName"] != ".png" || f.params["jsonResponse"] != "1" {
		t.Fatalf("params=%v", f.params)
	}
	if !bytes.Equal(f.png, validPNG()) {
		t.Fatal("png 不一致")
	}
}

func TestExecuteValidation(t *testing.T) {
	f := &fakeClient{}
	// 日期非法
	if _, err := Execute(context.Background(), f, Query{PngBase64: base64.StdEncoding.EncodeToString(validPNG()), LocalDate: "bad"}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("非法日期应 input: %v", err)
	}
	// 非 PNG
	if _, err := Execute(context.Background(), f, Query{PngBase64: base64.StdEncoding.EncodeToString([]byte("notpng")), LocalDate: "20240101"}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("非 PNG 应 input: %v", err)
	}
	if f.calls != 0 {
		t.Fatal("校验失败不应上传")
	}
}
