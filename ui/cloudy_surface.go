package ui

// Cloudy 的表面（AGPL-3.0，ui_pane.go）与 toast/scroll edge：
// pane/dialogPane 用 glass.Glass 的 tint 做半透明面板；toast 走 MyGo 的
// ToastViewportBase；scrollEdgeFade 是 Cloudy 的滚动边缘渐隐效果。

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

type paneInk struct {
	text, muted, faint, line, hover, press ui.Color
}

// inkOn 是面板上的文字色：深色面板/暗色主题用白，浅色用 #1d1d1f。
func (s *Shell) inkOn(onDark bool) paneInk {
	if onDark || s.pal.dark {
		w := ui.Hex("#ffffff")
		return paneInk{w, w.Alpha(0.60), w.Alpha(0.42), w.Alpha(0.10), w.Alpha(0.10), w.Alpha(0.16)}
	}
	ink := ui.Hex("#1d1d1f")
	return paneInk{ink, ink.Alpha(0.62), ink.Alpha(0.42), ink.Alpha(0.07), ink.Alpha(0.07), ink.Alpha(0.12)}
}

// pane 是 Cloudy 的浮层表面：阴影 + 玻璃 tint + 0.5 hairline。菜单、
// popover、toast 用；对话框用 dialogPane。
func (s *Shell) pane(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Shadow(0, 18, 44, -12, ui.RGBA(0, 0, 0, 0.45))
	return s.paneSurface(e, radius, onDark)
}

func (s *Shell) dialogPane(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Shadow(0, 18, 44, -12, ui.RGBA(0, 0, 0, 0.45))
	return s.paneSurface(e, radius, onDark)
}

func (s *Shell) paneSurface(e ui.Element, radius float32, onDark bool) ui.Element {
	if s.glassOff {
		return s.plainPane(e, onDark).Radius(radius)
	}
	dark := onDark || s.pal.dark
	e = e.Radius(radius)
	var tint ui.Color
	var line ui.Color
	switch {
	case dark && onDark:
		tint = ui.RGBA(14, 14, 18, 0.86)
		line = ui.RGBA(255, 255, 255, 0.14)
	case dark:
		tint = ui.RGBA(14, 14, 18, 0.62)
		line = ui.RGBA(255, 255, 255, 0.14)
	default:
		tint = ui.RGBA(250, 250, 252, 0.58)
		line = ui.RGBA(0, 0, 0, 0.10)
	}
	return e.Material(glass.Glass{Tint: tint}).Border(0.5, line)
}

// plainPane 是不用玻璃时的实心面板（保留给性能/降级路径）。
func (s *Shell) plainPane(e ui.Element, onDark bool) ui.Element {
	if onDark || s.pal.dark {
		return e.Background(ui.Hex("#232327")).Border(0.5, ui.RGBA(255, 255, 255, 0.12))
	}
	return e.Background(ui.Hex("#f6f6f8")).Border(0.5, ui.RGBA(0, 0, 0, 0.12))
}

// cloudyToasts 把 Shell.notice 的变化变成 Cloudy 风格的底部 toast，并在
// 每帧建一次 viewport。旧的内联 noticeBar 已由它替代。
func (s *Shell) cloudyToasts(c *ui.Context) {
	if s.notice != "" && s.notice != s.noticeToasted {
		s.noticeToasted = s.notice
		c.AddToast(ui.Toast{ID: s.notice, Title: s.notice, Description: "", Timeout: 4 * time.Second})
	} else if s.notice == "" {
		s.noticeToasted = ""
	}
	ink := s.inkOn(false)
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Padding(0, 0, 100, 0).AlignItems(ui.Center).Justify(ui.End).Gap(8)
		for _, t := range toasts {
			toast := ui.ToastBase(c, t)
			root := s.pane(toast.Root, PaneRadius, false)
			root.Row().Padding(10, 16).Gap(8).TextColor(ink.text)
			root.Children(func() {
				ui.Text(c, t.Title).FontSize(13).FontWeight(500).MaxLines(3).
					Wrap().MaxWidth(360)
			})
		}
	})
}

// scrollEdge 是 Cloudy 的滚动边缘（ui_main.go:691 / ui_player.go:577）：
// glass.ScrollEdge 的软渐变盖在滚动内容上，不拦指针。bottom 指定贴底边，
// 否则贴顶边；bg 是内容背后的底色。
const scrollEdgeDepth float32 = 34

func scrollFadeAmount(v, lo, hi float32) float32 {
	if hi == lo {
		return 0
	}
	t := (v - lo) / (hi - lo)
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

func scrollEdge(c *ui.Context, bg ui.Color, bottom bool) ui.Element {
	e := ui.Box(c).Absolute().Left(0).Right(0).Height(scrollEdgeDepth).PassThrough().
		Material(glass.ScrollEdge{Background: bg, Bottom: bottom})
	if bottom {
		return e.Bottom(0)
	}
	return e.Top(0)
}
