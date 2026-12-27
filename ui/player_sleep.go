package ui

// 播放栏「更多」弹层里的「定时关闭」区块：预设 10/20/30/60 分钟与自定义，
// 可选「播完当前曲」，动作暂停播放/退出应用；起计时后显示剩余并可取消。
// 计时本身在 services.SleepTimer 的墙钟 goroutine 里，主窗最小化/隐藏也继续。

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// 睡眠定时动作（与 wiredeps 映射到 services.SleepAction* 的字符串一致）。
const (
	sleepActionPause = "pause"
	sleepActionQuit  = "quit"
)

// sleepTimerState 读取睡眠定时状态；未接入时返回非活动。
func (s *Shell) sleepTimerState() (remaining time.Duration, active, pending bool, action string, finishCurrent bool) {
	if s.deps.SleepTimerState == nil {
		return 0, false, false, sleepActionPause, false
	}
	return s.deps.SleepTimerState()
}

// playerMoreSleep 画「定时关闭」区块。
func (s *Shell) playerMoreSleep(c *ui.Context, ink paneInk) {
	menuSectionTitle(c, s.tr("定时关闭"), ink)
	if s.deps.SleepTimerStart == nil || s.deps.SleepTimerState == nil {
		ui.Text(c, "未接入睡眠定时服务").FontSize(12).TextColor(ink.muted)
		return
	}

	rem, active, pending, _, _ := s.sleepTimerState()
	if active {
		// 每秒刷新剩余时间（窗口隐藏时帧暂停，恢复后再刷新；计时不受影响）。
		c.After(time.Second)
		txt := "剩余 " + formatClock(rem)
		if pending {
			txt = "播完当前曲后执行"
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, txt).FontSize(12).TextColor(ink.text).Grow(1)
			s.menuRowButton(c, "取消定时", ink, func() {
				if s.deps.SleepTimerCancel != nil {
					s.deps.SleepTimerCancel()
				}
				s.notice = "已取消定时关闭"
				s.refresh()
			})
		})
		return
	}

	// 动作：暂停播放 / 退出应用。
	sel := s.sleepAction
	if cloudySegmentedNamed(c, "定时动作", &sel, "暂停播放", "退出应用") {
		s.sleepAction = sel
	}
	// 播完当前曲。
	settingSwitch(c, &s.sleepFinish)
	// 预设时长。
	ui.Row(c).FillWidth().Gap(6).Children(func() {
		for _, m := range []int{10, 20, 30, 60} {
			mm := m
			if s.sleepPresetButton(c, fmt.Sprintf("%d 分钟", mm), ink) {
				s.startSleepTimer(mm)
			}
		}
	})
	// 自定义时长（1–180 分钟）。
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Slider(c, &s.sleepCustomMin, 1, 180).Grow(1).Label("自定义分钟")
		ui.Text(c, fmt.Sprintf("%.0f 分钟", s.sleepCustomMin)).FontSize(12).
			TextColor(ink.muted).Width(56)
	})
	s.menuRowButton(c, "按自定义时长开始", ink, func() {
		s.startSleepTimer(int(s.sleepCustomMin + 0.5))
	})
}

// sleepPresetButton 是一个小胶囊预设按钮，返回是否被点击。
func (s *Shell) sleepPresetButton(c *ui.Context, label string, ink paneInk) bool {
	b := ui.ButtonBase(c).Height(28).PaddingX(10).Radius(ControlRadius).
		AlignItems(ui.Center).Label(label)
	if b.Hovered() {
		b = b.Background(s.pal.hover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(ink.text).SingleLine()
	})
	return b.Clicked()
}

// startSleepTimer 起计时并给出提示。minutes<=0 或未接入时忽略。
func (s *Shell) startSleepTimer(minutes int) {
	if minutes <= 0 || s.deps.SleepTimerStart == nil {
		return
	}
	action := sleepActionPause
	if s.sleepAction == 1 {
		action = sleepActionQuit
	}
	finish := s.sleepFinish
	s.deps.SleepTimerStart(minutes, action, finish)
	act := "暂停播放"
	if action == sleepActionQuit {
		act = "退出应用"
	}
	if finish {
		s.notice = fmt.Sprintf("定时关闭：%d 分钟后（播完当前曲）%s", minutes, act)
	} else {
		s.notice = fmt.Sprintf("定时关闭：%d 分钟后%s", minutes, act)
	}
	s.refresh()
}

// sleepTimerBarIndicator 在播放栏显示定时剩余与入口提示；活动时每秒请求重绘。
func (s *Shell) sleepTimerBarIndicator(c *ui.Context) {
	rem, active, pending, _, _ := s.sleepTimerState()
	if !active {
		return
	}
	c.After(time.Second)
	txt := "⏰ " + formatClock(rem)
	if pending {
		txt = "⏰ 曲末"
	}
	ui.Text(c, txt).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine()
}
