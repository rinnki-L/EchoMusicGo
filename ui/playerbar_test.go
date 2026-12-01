package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPlayerBarLayout 钉住播放栏视觉对齐上游后的关键呈现：单行「标题-歌手」、
// mm:ss 补零时间、右侧动作标签仍在（帧测试按可读文本断言）。
func TestPlayerBarLayout(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, want := range []string{"晴天", "歌手", "00:00", "歌词", "资料"} {
		if !tt.HasText(want) {
			t.Errorf("播放栏缺少 %q", want)
		}
	}
	// 时间格式由 TestFormatClock 精确钉住（mm:ss 两位补零）。
	// 队列按钮带数量标签仍在（交互测试依赖此文案）。
	if !tt.HasText("队列 (0)") {
		t.Error("缺少队列按钮标签")
	}
}

func TestFormatClock(t *testing.T) {
	cases := map[int]string{0: "00:00", 5: "00:05", 65: "01:05", 3599: "59:59", 3661: "61:01"}
	for sec, want := range cases {
		if got := formatClock(time.Duration(sec) * time.Second); got != want {
			t.Errorf("formatClock(%ds)=%q want %q", sec, got, want)
		}
	}
}
