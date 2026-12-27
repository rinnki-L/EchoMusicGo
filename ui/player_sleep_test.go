package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSleepTimerStartMapsAction(t *testing.T) {
	var gotMin int
	var gotAction string
	var gotFinish bool
	s := newTestShell(ShellDeps{
		Player:           &fakePlayer{dur: 200 * time.Second},
		SleepTimerStart:  func(m int, a string, f bool) { gotMin, gotAction, gotFinish = m, a, f },
		SleepTimerCancel: func() {},
		SleepTimerState:  func() (time.Duration, bool, bool, string, bool) { return 0, false, false, "pause", false },
	})

	// 默认暂停 + 播完当前曲。
	s.sleepAction = 0
	s.sleepFinish = true
	s.startSleepTimer(25)
	if gotMin != 25 || gotAction != "pause" || !gotFinish {
		t.Fatalf("start = %d/%s/%v，想要 25/pause/true", gotMin, gotAction, gotFinish)
	}

	// 退出动作、非播完。
	s.sleepAction = 1
	s.sleepFinish = false
	s.startSleepTimer(10)
	if gotMin != 10 || gotAction != "quit" || gotFinish {
		t.Fatalf("start = %d/%s/%v，想要 10/quit/false", gotMin, gotAction, gotFinish)
	}

	// 非法分钟忽略，不覆盖上次记录。
	gotMin = -1
	s.startSleepTimer(0)
	if gotMin != -1 {
		t.Fatalf("minutes<=0 不应调用 Start，got %d", gotMin)
	}
}

// 定时区块在「未启用 / 计时中 / 等曲末」三种状态下整帧构建不 panic。
func TestSleepTimerMenuFrames(t *testing.T) {
	state := struct {
		rem    time.Duration
		active bool
		pend   bool
	}{}
	s := newTestShell(ShellDeps{
		Player:           &fakePlayer{dur: 200 * time.Second},
		SleepTimerStart:  func(int, string, bool) {},
		SleepTimerCancel: func() {},
		SleepTimerState: func() (time.Duration, bool, bool, string, bool) {
			return state.rem, state.active, state.pend, "pause", false
		},
	})
	s.playerMenuOpen = true
	view := func(c *ui.Context) {
		s.playerMenuOpen = true
		s.playerMoreMenu(c)
	}
	tt := ui.NewTester(view, 800, 600)

	// 未启用：显示预设/自定义。
	state.active, state.pend = false, false
	tt.Frame()

	// 计时中：显示剩余。
	state.active, state.pend, state.rem = true, false, 90*time.Second
	tt.Frame()

	// 等曲末：显示「播完当前曲后执行」。
	state.active, state.pend, state.rem = true, true, 0
	tt.Frame()
}
