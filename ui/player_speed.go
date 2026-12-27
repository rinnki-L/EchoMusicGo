package ui

// 播放栏「更多」弹层里的「播放速度」区块：0.1–5x 滑杆、常用预设、保调开关、
// 重置与当前倍速显示。倍速与保调经可选接口落到 *player.Player；不在
// PlayerControl 里加方法是刻意的——只有这个弹层用得到，fake 播放器不必全实现。
//
// 持久化决定：不持久化默认倍速，重启回 1.0x（避免下次启动意外高速播放）；
// 播放器本身在切歌/预加载换源时会保留当前倍速，故单次运行内切歌不丢。

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// speedPresetList 是常用倍速预设。
var speedPresetList = []float64{0.5, 0.75, 1, 1.25, 1.5, 2, 3}

const (
	speedMin = 0.1
	speedMax = 5.0
)

// applySpeed 把倍速收敛到 [0.1,5] 并落到播放器（若支持）。
func (s *Shell) applySpeed(v float64) {
	v = clampF(v, speedMin, speedMax)
	s.speedUI = v
	if sp, ok := s.player.(interface{ SetSpeed(float64) }); ok {
		sp.SetSpeed(v)
	}
}

// applyPreservesPitch 把保调开关落到播放器（若支持）。
func (s *Shell) applyPreservesPitch(on bool) {
	s.speedPreserves = on
	if sp, ok := s.player.(interface{ SetPreservesPitch(bool) }); ok {
		sp.SetPreservesPitch(on)
	}
}

// playerMoreSpeed 画「播放速度」区块。
func (s *Shell) playerMoreSpeed(c *ui.Context, ink paneInk) {
	menuSectionTitle(c, s.tr("播放速度"), ink)

	// 当前倍速 + 保调开关。
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, fmt.Sprintf("当前 %gx", s.speedUI)).FontSize(12).
			TextColor(ink.text).Grow(1)
		ui.Text(c, "保持音高").FontSize(12).TextColor(ink.muted)
		if settingSwitch(c, &s.speedPreserves).Changed() {
			s.applyPreservesPitch(s.speedPreserves)
		}
	})

	// 0.1–5x 滑杆。
	if sl := ui.Slider(c, &s.speedUI, speedMin, speedMax).Label("播放速度倍率"); sl.Changed() {
		s.applySpeed(s.speedUI)
	}

	// 预设。
	ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
		cur := s.speedUI
		for _, p := range speedPresetList {
			pp := p
			label := fmt.Sprintf("%gx", pp)
			if s.speedPresetButton(c, label, ink, npAbs32(float32(cur-pp)) < 0.001) {
				s.applySpeed(pp)
				s.refresh()
			}
		}
	})

	// 重置。
	s.menuRowButton(c, "重置 1.0x", ink, func() {
		s.applySpeed(1)
		s.refresh()
	})
}

// speedPresetButton 是一个可选中的小胶囊按钮，返回是否被点击。
func (s *Shell) speedPresetButton(c *ui.Context, label string, ink paneInk, selected bool) bool {
	b := ui.ButtonBase(c).Height(28).PaddingX(10).Radius(ControlRadius).
		AlignItems(ui.Center).Label(label)
	switch {
	case selected:
		b = b.Background(c.Theme().Accent.Alpha(0.18))
	case b.Hovered():
		b = b.Background(s.pal.hover)
	}
	b.Children(func() {
		color := ink.text
		weight := 400
		if selected {
			color = c.Theme().Accent
			weight = 600
		}
		ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(color).SingleLine()
	})
	return b.Clicked()
}

// speedBarIndicator 在播放栏显示非 1x 的当前倍速提示。
func (s *Shell) speedBarIndicator(c *ui.Context) {
	if npAbs32(float32(s.speedUI-1)) < 0.001 {
		return
	}
	ui.Text(c, fmt.Sprintf("%gx", s.speedUI)).FontSize(11).
		TextColor(c.Theme().TextMuted).SingleLine()
}
