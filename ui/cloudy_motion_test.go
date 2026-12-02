package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Cloudy 三档动效：off/lite 下动画压成瞬变，完整档才有 duration。

func TestMotionLevels(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(func(c *ui.Context) {
		s.applyTheme(c)
	}, 200, 100)

	for _, level := range []int{motionFull, motionLite, motionOff} {
		s.motionLevel = level
		tt.Frame()
		if motionLevel != level {
			t.Fatalf("动效档位 = %d, want %d", motionLevel, level)
		}
		want := level == motionFull
		if motionEnabled != want {
			t.Fatalf("level=%d motionEnabled=%v, want %v", level, motionEnabled, want)
		}
		a := motionAnim(time.Second)
		if want && a.Duration == 0 {
			t.Fatalf("完整档动画被压成瞬变")
		}
		if !want && a.Duration != 0 {
			t.Fatalf("level=%d 动画未被压成瞬变：%+v", level, a)
		}
	}
}
