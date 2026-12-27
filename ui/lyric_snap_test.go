package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// snapToLyricLine 选最近一行句首；并列时保留先遇到的（起始）行。
func TestSnapToLyricLine(t *testing.T) {
	lines := []LyricLine{{At: 0}, {At: 10 * time.Second}, {At: 20 * time.Second}}
	cases := []struct {
		target time.Duration
		want   time.Duration
	}{
		{4 * time.Second, 0},
		{6 * time.Second, 10 * time.Second},
		{14 * time.Second, 10 * time.Second},
		{16 * time.Second, 20 * time.Second},
		{20 * time.Second, 20 * time.Second},
	}
	for _, c := range cases {
		if got := snapToLyricLine(lines, c.target); got != c.want {
			t.Errorf("snap(%v)=%v，期望 %v", c.target, got, c.want)
		}
	}
	// 空列表原样返回。
	if got := snapToLyricLine(nil, 5*time.Second); got != 5*time.Second {
		t.Fatalf("空列表=%v", got)
	}
}

func TestSnapSeekToggle(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{{At: 0}, {At: 10 * time.Second}}}

	s.lyricSnap = true
	if got := s.snapSeek(6 * time.Second); got != 10*time.Second {
		t.Fatalf("开启吸附=%v，期望 10s", got)
	}

	s.lyricSnap = false
	if got := s.snapSeek(6 * time.Second); got != 6*time.Second {
		t.Fatalf("关闭吸附=%v，期望原值 6s", got)
	}

	// 开启但没有歌词：原样。
	s.lyricSnap = true
	s.lyricDoc = nil
	if got := s.snapSeek(6 * time.Second); got != 6*time.Second {
		t.Fatalf("无歌词=%v，期望 6s", got)
	}
}

// 设置页歌词组里有「进度条歌词吸附」开关。
func TestSettingsLyricSnapRow(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 1500)
	tt.Frame()
	if !tt.HasText("进度条歌词吸附") {
		t.Fatalf("设置页缺少进度条歌词吸附；实际=%q", tt.Texts())
	}
}
