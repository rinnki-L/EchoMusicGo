package apivalidate

import (
	"strings"
	"testing"

	"probe/apierr"
)

// TestHash32 对齐 song_climax.rs:53 valid_hash：长度 32 + ASCII hex。
func TestHash32(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want bool
	}{
		{"32 lowercase hex", "fc4be23b4e972707f36b8a828a93ba8a", true},
		{"32 uppercase hex", "FC4BE23B4E972707F36B8A828A93BA8A", true},
		{"mixed case", "aBcDeF0123456789aBcDeF0123456789", true},
		{"all zeros", "00000000000000000000000000000000", true},
		{"31 chars", "fc4be23b4e972707f36b8a828a93ba8", false},
		{"33 chars", "fc4be23b4e972707f36b8a828a93ba8aa", false},
		{"empty", "", false},
		{"non-hex g", "gc4be23b4e972707f36b8a828a93ba8a", false},
		{"non-hex z", "fc4be23b4e972707f36b8a828a93ba8z", false},
		{"with hyphen", "fc4be23b-4e972707f36b8a828a93ba8a", false},
		{"non-ascii fullwidth", "ｆc4be23b4e972707f36b8a828a93ba8a", false},
		{"whitespace padded", " fc4be23b4e972707f36b8a828a93ba8 ", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Hash32(tc.s); got != tc.want {
				t.Errorf("Hash32(%q)=%v，期望 %v", tc.s, got, tc.want)
			}
		})
	}
}

// TestDecimalID 对齐 decimal()：纯十进制字符串，拒绝空串/负号/点/空白/指数。
func TestDecimalID(t *testing.T) {
	tests := []struct {
		s    string
		want bool
	}{
		{"123", true},
		{"0", true},
		{"000123", true},
		{"32042818", true},
		{"", false},
		{"-1", false},
		{"+1", false},
		{"1.0", false},
		{"1e3", false},
		{" 123", false},
		{"123 ", false},
		{"12a", false},
	}
	for _, tc := range tests {
		if got := DecimalID(tc.s); got != tc.want {
			t.Errorf("DecimalID(%q)=%v，期望 %v", tc.s, got, tc.want)
		}
	}
}

// TestPage 覆盖正常边界与失败 kind。
func TestPage(t *testing.T) {
	tests := []struct {
		name    string
		page    uint32
		size    uint32
		min     uint32
		max     uint32
		wantErr bool
	}{
		{"default OK", 1, 30, 1, 100, false},
		{"at lower bound", 1, 1, 1, 100, false},
		{"at upper bound", 99, 100, 1, 100, false},
		{"zero page", 0, 30, 1, 100, true},
		{"size below min", 1, 0, 1, 100, true},
		{"size above max", 1, 101, 1, 100, true},
		{"custom range", 2, 50, 10, 60, false},
		{"custom range below", 2, 9, 10, 60, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := Page(tc.page, tc.size, tc.min, tc.max)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Page(%d,%d,%d,%d)=%v，期望 err=%v", tc.page, tc.size, tc.min, tc.max, err, tc.wantErr)
			}
			if err != nil {
				apiErr, ok := err.(*apierr.ApiError)
				if !ok || apiErr.Kind != apierr.KindInput {
					t.Errorf("错误 kind=%v，期望 input", err)
				}
				text := err.Error()
				for _, secret := range []string{"token", "signature", "http", "key="} {
					if strings.Contains(strings.ToLower(text), secret) {
						t.Errorf("错误文本泄露 %q: %s", secret, text)
					}
				}
			}
		})
	}
}
