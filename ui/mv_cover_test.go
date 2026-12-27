package ui

import (
	"testing"

	"probe/domain"
)

// TestMvCoverURLFallback：优先 search 计算的 CoverURL，空则回退 ThumbnailFile。
func TestMvCoverURLFallback(t *testing.T) {
	cases := []struct {
		name  string
		cover string
		thumb string
		want  string
	}{
		{"prefers_cover", "https://imge.kugou.com/mvhdpic/400/x.jpg", "https://t/y.jpg", "https://imge.kugou.com/mvhdpic/400/x.jpg"},
		{"fallback_thumbnail", "", "https://t/y.jpg", "https://t/y.jpg"},
		{"both_empty", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mvCoverURL(domain.MvSummary{CoverURL: tc.cover, ThumbnailFile: tc.thumb}); got != tc.want {
				t.Fatalf("mvCoverURL=%q，期望 %q", got, tc.want)
			}
		})
	}
}
