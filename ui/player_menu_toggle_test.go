package ui

// 「更多」弹层开关与播放栏指示器（倍速/定时剩余）的帧测试。

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPlayerMenuToggleAndClose(t *testing.T) {
	s := newTestShell(ShellDeps{Player: &fakePlayer{}})
	if s.playerMenuOpen {
		t.Fatal("默认弹层应关闭")
	}
	s.togglePlayerMenu()
	if !s.playerMenuOpen {
		t.Fatal("toggle 后应打开")
	}
	s.closePlayerMenu()
	if s.playerMenuOpen {
		t.Fatal("close 后应关闭")
	}
}

// 播放栏指示器：定时活动 + 非 1x 倍速时整帧构建不 panic。
func TestPlayerBarIndicatorsFrameBuilds(t *testing.T) {
	p := &speedFakePlayer{fakePlayer: fakePlayer{dur: 200 * time.Second, pos: 3 * time.Second}, speed: 1.5}
	s := newTestShell(ShellDeps{
		Player: p,
		SleepTimerState: func() (time.Duration, bool, bool, string, bool) {
			return 90 * time.Second, true, false, "pause", false
		},
	})
	s.player = p
	s.hasPlaying = true
	view := func(c *ui.Context) {
		ui.Row(c).FillWidth().Children(func() {
			s.sleepTimerBarIndicator(c)
			s.speedBarIndicator(c)
		})
	}
	tt := ui.NewTester(view, 400, 40)
	tt.Frame()
}
