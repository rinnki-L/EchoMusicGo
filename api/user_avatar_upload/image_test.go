package user_avatar_upload

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"probe/apierr"
)

func TestChecksumFixedVector(t *testing.T) {
	// 固定向量：上游 tests/protocol.rs:96-103。
	got, apiErr := Checksum("20261010")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got != "021afcfed35175f9a266fe68ccda4c29" {
		t.Fatalf("checksum=%q", got)
	}
	// 闰年分支：能被 4 整除且（不能被 100 整除或能被 400 整除）。
	for _, date := range []string{"20240229", "20000229"} {
		if _, apiErr := Checksum(date); apiErr != nil {
			t.Fatalf("%s 应合法: %v", date, apiErr)
		}
	}
	// 上游同一测试列出的非法日期。
	for _, date := range []string{
		"20260229", "19000229", "20261301", "20261000", "00000101",
		"2026101", "2026-10-10", "", "abcdefgh",
	} {
		if _, apiErr := Checksum(date); apiErr == nil || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%q 应 input 错误: %v", date, apiErr)
		}
	}
}

func encode(raw []byte) string { return base64.StdEncoding.EncodeToString(raw) }

func TestBuildUploadMultipartExactBytes(t *testing.T) {
	image := append([]byte("\x89PNG\r\n\x1a\n"), []byte("payload")...)
	plan, apiErr := buildUpload(Query{ImageBase64: encode(image), LocalDate: "20261010"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if plan.contentType != "multipart/form-data; boundary=EchoMusicAvatarBoundary" {
		t.Fatalf("contentType=%q", plan.contentType)
	}
	if plan.extension != "png" {
		t.Fatalf("extension=%q", plan.extension)
	}
	checksumValue, _ := Checksum("20261010")
	want := "--EchoMusicAvatarBoundary\r\n" +
		"Content-Disposition: form-data; name=\"type\"\r\n\r\n" +
		"kugouicon\r\n" +
		"--EchoMusicAvatarBoundary\r\n" +
		"Content-Disposition: form-data; name=\"md5\"\r\n\r\n" +
		checksumValue + "\r\n" +
		"--EchoMusicAvatarBoundary\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"avatar.png\"\r\n" +
		"Content-Type: image/png\r\n\r\n"
	expected := append([]byte(want), image...)
	expected = append(expected, []byte("\r\n--EchoMusicAvatarBoundary--\r\n")...)
	if !bytes.Equal(plan.body, expected) {
		t.Fatalf("multipart 字节不符:\n got=%q\nwant=%q", plan.body, expected)
	}
}

func TestBuildUploadDetectsImageTypes(t *testing.T) {
	cases := []struct {
		image []byte
		ext   string
		mime  string
	}{
		{[]byte("GIF87a...."), "gif", "image/gif"},
		{[]byte("GIF89a...."), "gif", "image/gif"},
		{[]byte("\xff\xd8\xff\xe0rest"), "jpg", "image/jpeg"},
	}
	for _, tc := range cases {
		plan, apiErr := buildUpload(Query{ImageBase64: encode(tc.image), LocalDate: "20261010"})
		if apiErr != nil {
			t.Fatalf("%q: %v", tc.image, apiErr)
		}
		if plan.extension != tc.ext {
			t.Fatalf("extension=%q want %q", plan.extension, tc.ext)
		}
		if !strings.Contains(string(plan.body), "filename=\"avatar."+tc.ext+"\"") ||
			!strings.Contains(string(plan.body), "Content-Type: "+tc.mime) {
			t.Fatalf("multipart 缺少 %s/%s 标记", tc.ext, tc.mime)
		}
	}
}

func TestBuildUploadBoundaryAvoidsImageBytes(t *testing.T) {
	// 图片字节里含初始 boundary 时，boundary 追加 x 直到不冲突。
	image := append([]byte("\x89PNG\r\n\x1a\n"), []byte("...EchoMusicAvatarBoundaryx...")...)
	plan, apiErr := buildUpload(Query{ImageBase64: encode(image), LocalDate: "20261010"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if plan.contentType != "multipart/form-data; boundary=EchoMusicAvatarBoundaryxx" {
		t.Fatalf("boundary=%q", plan.contentType)
	}
}

func TestBuildUploadInputErrors(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), []byte("x")...)
	cases := []struct {
		name  string
		query Query
		msg   string
	}{
		{"invalid-base64", Query{ImageBase64: "!!!!", LocalDate: "20261010"}, "图片数据无效"},
		{"empty-image", Query{ImageBase64: "", LocalDate: "20261010"}, "头像图片不能超过 8 MB"},
		{"unknown-format", Query{ImageBase64: encode([]byte("BM......")), LocalDate: "20261010"}, "请选择 JPEG、PNG 或 GIF 图片"},
		{"invalid-date", Query{ImageBase64: encode(png), LocalDate: "2026-10-10"}, "图片上传日期无效"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, apiErr := buildUpload(tc.query)
			if apiErr == nil || apiErr.Kind != apierr.KindInput || apiErr.Message != tc.msg {
				t.Fatalf("apiErr=%v", apiErr)
			}
		})
	}
}

func TestBuildUploadRejectsOversizeBase64(t *testing.T) {
	// 上游先按 base64 文本长度拦：LIMIT.div_ceil(3)*4。
	oversize := strings.Repeat("A", (maxImageBytes+2)/3*4+1)
	_, apiErr := buildUpload(Query{ImageBase64: oversize, LocalDate: "20261010"})
	if apiErr == nil || apiErr.Kind != apierr.KindInput ||
		apiErr.Message != "头像图片不能超过 8 MB" {
		t.Fatalf("超长 base64 应 input: %v", apiErr)
	}
}
