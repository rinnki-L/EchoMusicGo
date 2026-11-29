package lyric

import (
	"encoding/json"
	"strings"
	"testing"

	"probe/apierr"
)

// TestConvertFormats 对齐 lyric.rs:88-95 的三种 contenttype 固定断言：
// 0→krc、1→lrc、2→text，content 原样透传，encoding 固定 base64。
func TestConvertFormats(t *testing.T) {
	cases := []struct {
		contentType uint32
		wantFormat  string
	}{
		{0, "krc"},
		{1, "lrc"},
		{2, "text"},
	}
	for _, tc := range cases {
		raw, err := json.Marshal(map[string]any{
			"status":      200,
			"error_code":  0,
			"contenttype": tc.contentType,
			"content":     "encoded-document",
		})
		if err != nil {
			t.Fatal(err)
		}
		got, err := Convert(raw)
		if err != nil {
			t.Fatalf("contenttype=%d: 意外错误 %v", tc.contentType, err)
		}
		if got.Format != tc.wantFormat {
			t.Errorf("contenttype=%d: format=%q，期望 %q", tc.contentType, got.Format, tc.wantFormat)
		}
		if got.Encoding != "base64" {
			t.Errorf("contenttype=%d: encoding=%q，期望 base64", tc.contentType, got.Encoding)
		}
		if got.Content != "encoded-document" {
			t.Errorf("contenttype=%d: content=%q，期望原样透传", tc.contentType, got.Content)
		}
		// DTO 按上游 serde 形状序列化（format/encoding/content 三个字段）。
		encoded, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var shape map[string]any
		if err := json.Unmarshal(encoded, &shape); err != nil {
			t.Fatal(err)
		}
		if len(shape) != 3 || shape["format"] != tc.wantFormat ||
			shape["encoding"] != "base64" || shape["content"] != "encoded-document" {
			t.Errorf("contenttype=%d: DTO 序列化形状异常 %s", tc.contentType, encoded)
		}
	}
}

// TestConvertErrors 对齐 lyric.rs:96-97 + 38-46：
// contenttype=3→unsupported；status=0→business；成功但 error_code≠0→business；
// content>4MiB→resource_limit；坏 JSON→decode。
func TestConvertErrors(t *testing.T) {
	largeContent := strings.Repeat("A", maxContentBytes+1)
	cases := []struct {
		name     string
		raw      string
		wantKind string
		wantCode bool // 是否要求 ApiError.Code 存在
	}{
		{
			name:     "unsupported contenttype",
			raw:      `{"status":200,"error_code":0,"contenttype":3}`,
			wantKind: apierr.KindUnsupported,
		},
		{
			name:     "status 0 business",
			raw:      `{"status":0,"error_code":1,"contenttype":0}`,
			wantKind: apierr.KindBusiness,
			wantCode: true,
		},
		{
			name:     "error_code not zero business",
			raw:      `{"status":200,"error_code":35005,"contenttype":0,"content":"x"}`,
			wantKind: apierr.KindBusiness,
			wantCode: true,
		},
		{
			name:     "content over 4MiB",
			raw:      `{"status":200,"error_code":0,"contenttype":0,"content":"` + largeContent + `"}`,
			wantKind: apierr.KindResourceLimit,
		},
		{
			name:     "bad json",
			raw:      `not-json`,
			wantKind: apierr.KindDecode,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Convert([]byte(tc.raw))
			if err == nil {
				t.Fatalf("期望错误，实际得到 %+v", got)
			}
			apiErr, ok := err.(*apierr.ApiError)
			if !ok {
				t.Fatalf("错误类型 %T，期望 *apierr.ApiError", err)
			}
			if apiErr.Kind != tc.wantKind {
				t.Errorf("kind=%q，期望 %q（%s）", apiErr.Kind, tc.wantKind, apiErr.Error())
			}
			if tc.wantCode && apiErr.Code == nil {
				t.Errorf("期望携带业务 code，实际 %s", apiErr.Error())
			}
		})
	}
}

// TestConvertContentTypeBoundary 确认 4MiB 恰好等于上限时放行（上游用 > 而非 >=）。
func TestConvertContentTypeBoundary(t *testing.T) {
	raw, err := json.Marshal(map[string]any{
		"status":      200,
		"error_code":  0,
		"contenttype": 2,
		"content":     strings.Repeat("B", maxContentBytes),
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Convert(raw)
	if err != nil {
		t.Fatalf("4MiB 恰好等于上限应放行，实际 %v", err)
	}
	if len(got.Content) != maxContentBytes {
		t.Errorf("content 长度 %d，期望 %d", len(got.Content), maxContentBytes)
	}
}
