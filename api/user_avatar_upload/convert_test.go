package user_avatar_upload

import (
	"testing"

	"probe/apierr"
)

func TestUploadedFileSuccess(t *testing.T) {
	file, apiErr := UploadedFile([]byte(`{"IsSuccess":true,"FileName":["avatar.png"]}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if file != "avatar.png" {
		t.Fatalf("file=%q", file)
	}
	// 标量容错：字符串 "true" 与数字 1 都表示成功。
	for _, payload := range []string{
		`{"IsSuccess":"true","FileName":["a.png"]}`,
		`{"IsSuccess":1,"FileName":["a.png"]}`,
	} {
		if got, apiErr := UploadedFile([]byte(payload)); apiErr != nil || got != "a.png" {
			t.Fatalf("%s: file=%q err=%v", payload, got, apiErr)
		}
	}
}

func TestUploadedFileOnlyUsesFirstElement(t *testing.T) {
	// 上游只取 FileName 的第一个元素；首元素为空即 decode 失败（不看后面的）。
	if _, apiErr := UploadedFile([]byte(`{"IsSuccess":true,"FileName":["","second.png"]}`)); apiErr == nil ||
		apiErr.Kind != apierr.KindDecode {
		t.Fatalf("首元素为空应 decode: %v", apiErr)
	}
	file, apiErr := UploadedFile([]byte(`{"IsSuccess":true,"FileName":["first.png","second.png"]}`))
	if apiErr != nil || file != "first.png" {
		t.Fatalf("file=%q err=%v", file, apiErr)
	}
}

func TestUploadedFileFailures(t *testing.T) {
	// 上传失败：business「头像上传失败」。
	for _, payload := range []string{
		`{"IsSuccess":false,"FileName":[]}`,
		`{"IsSuccess":"false","FileName":["a.png"]}`,
		`{"IsSuccess":0,"FileName":["a.png"]}`,
	} {
		_, apiErr := UploadedFile([]byte(payload))
		if apiErr == nil || apiErr.Kind != apierr.KindBusiness || apiErr.Message != "头像上传失败" {
			t.Fatalf("%s: %v", payload, apiErr)
		}
	}
	// 成功但文件名缺失/null/空对象 → decode（response::list 语义）。
	for _, payload := range []string{
		`{"IsSuccess":true}`,
		`{"IsSuccess":true,"FileName":null}`,
		`{"IsSuccess":true,"FileName":{}}`,
		`{"IsSuccess":true,"FileName":[]}`,
	} {
		if _, apiErr := UploadedFile([]byte(payload)); apiErr == nil ||
			apiErr.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", payload, apiErr)
		}
	}
}

func TestUploadedFileMalformed(t *testing.T) {
	for _, payload := range []string{
		`not-json`,
		`[]`,
		`{"IsSuccess":"unknown","FileName":["a.png"]}`,
		`{"IsSuccess":true,"FileName":"a.png"}`,
		`{"IsSuccess":true,"FileName":[{}]}`,
	} {
		if _, apiErr := UploadedFile([]byte(payload)); apiErr == nil ||
			apiErr.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", payload, apiErr)
		}
	}
	// 数字元素按 response::text 转成精确文本（与上游 list::<String> 一致）。
	if file, apiErr := UploadedFile([]byte(`{"IsSuccess":true,"FileName":[5]}`)); apiErr != nil ||
		file != "5" {
		t.Fatalf("file=%q err=%v", file, apiErr)
	}
	// 缺 IsSuccess 键：仓库既有的「缺键当零值」宽容语义（见 AGENTS.md
	// 「Go 比上游宽松」8 处差异），落成 false → business 而不是 decode。
	if _, apiErr := UploadedFile([]byte(`{"FileName":["a.png"]}`)); apiErr == nil ||
		apiErr.Kind != apierr.KindBusiness {
		t.Fatalf("缺 IsSuccess 应 business: %v", apiErr)
	}
}
