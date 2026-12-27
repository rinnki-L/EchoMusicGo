package ui

// 播放栏「更多」弹层：倍速 / A-B 循环 / 定时关闭。弹层从播放栏右侧按钮打开，
// 定位在播放栏上方；点弹层外关闭。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// togglePlayerMenu 切换「更多」弹层。
func (s *Shell) togglePlayerMenu() {
	s.playerMenuOpen = !s.playerMenuOpen
	s.refresh()
}

func (s *Shell) closePlayerMenu() {
	if s.playerMenuOpen {
		s.playerMenuOpen = false
		s.refresh()
	}
}

// playerMoreMenu 画出「更多」弹层。无激活/无播放器时为空操作。
func (s *Shell) playerMoreMenu(c *ui.Context) {
	if !s.playerMenuOpen {
		return
	}
	w, h := c.Size()
	const width = float32(320)
	ink := s.inkOn(false)
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			OnClick(func() { s.closePlayerMenu() })
		// 定位到播放栏右上方（播放栏 Bottom 12、高 80 → 距底 92）。
		panel := ui.Column(c).Absolute().Right(20).Bottom(104).Width(width).
			Padding(14).Gap(10)
		s.pane(panel, CardRadius, false).Children(func() {
			ui.Text(c, s.tr("播放设置")).FontSize(13).FontWeight(700).TextColor(ink.text)
			s.playerMoreSpeed(c, ink) // 播放速度（Task 6）
			s.playerMoreLoop(c, ink)  // A-B 循环（Task 2）
			s.playerMoreSleep(c, ink) // 定时关闭（Task 5）
		})
	})
}

// menuSectionTitle 是弹层内的小标题。
func menuSectionTitle(c *ui.Context, text string, ink paneInk) {
	ui.Text(c, text).FontSize(12).FontWeight(600).TextColor(ink.muted)
}

// menuRowButton 是弹层里的一行文字按钮（FillWidth、hover 底、可点）。
func (s *Shell) menuRowButton(c *ui.Context, label string, ink paneInk, do func()) {
	b := ui.ButtonBase(c).FillWidth().Height(32).Padding(0, 10).
		Radius(ControlRadius).AlignItems(ui.Center).Label(label)
	if b.Hovered() {
		b = b.Background(s.pal.hover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(ink.text).SingleLine()
	})
	if b.Clicked() && do != nil {
		do()
	}
}

// playerMoreLoop 是 A-B 循环区块：设 A / 设 B / 清除 + 当前区间显示。
func (s *Shell) playerMoreLoop(c *ui.Context, ink paneInk) {
	menuSectionTitle(c, s.tr("A-B 循环"), ink)

	appliedA, appliedB, applied := time.Duration(0), time.Duration(0), false
	if lp, ok := s.player.(interface {
		LoopRange() (time.Duration, time.Duration, bool)
	}); ok {
		appliedA, appliedB, applied = lp.LoopRange()
	}

	// 状态行
	status := s.tr("未设置")
	if applied {
		status = formatClock(appliedA) + " – " + formatClock(appliedB)
	} else if s.loopHasA {
		status = "A " + formatClock(s.loopA) + "（再设 B）"
	}
	ui.Text(c, status).FontSize(12).TextColor(ink.muted)

	ui.Row(c).FillWidth().Gap(8).Children(func() {
		s.menuRowButton(c, s.tr("设 A（当前）"), ink, func() {
			pos := s.playerPosition()
			s.loopHasA, s.loopA = true, pos
			if s.loopHasB {
				s.applyLoopRange()
			}
			s.refresh()
		})
		s.menuRowButton(c, s.tr("设 B（当前）"), ink, func() {
			pos := s.playerPosition()
			s.loopHasB, s.loopB = true, pos
			if s.loopHasA {
				s.applyLoopRange()
			}
			s.refresh()
		})
	})
	if applied {
		s.menuRowButton(c, s.tr("清除 A-B"), ink, func() {
			s.clearLoopRange()
			s.refresh()
		})
	}
}

// applyLoopRange 在 A/B 都就绪且 B>A 时落到播放器；否则给出提示。
func (s *Shell) applyLoopRange() {
	sp, ok := s.player.(interface {
		SetLoopRange(start, end time.Duration) bool
	})
	if !ok || !s.loopHasA || !s.loopHasB {
		return
	}
	if s.loopB <= s.loopA {
		s.notice = "B 点必须在 A 点之后"
		return
	}
	if !sp.SetLoopRange(s.loopA, s.loopB) {
		s.notice = "无法设置 A-B 循环（音源时长未知或区间无效）"
		return
	}
	s.notice = "A-B 循环：" + formatClock(s.loopA) + " – " + formatClock(s.loopB)
}

// clearLoopRange 清除播放器与暂存的 A/B 点。
func (s *Shell) clearLoopRange() {
	if lc, ok := s.player.(interface{ ClearLoop() }); ok {
		lc.ClearLoop()
	}
	s.loopHasA, s.loopHasB = false, false
	s.loopA, s.loopB = 0, 0
}
