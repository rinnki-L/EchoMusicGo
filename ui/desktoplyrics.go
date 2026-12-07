package ui

// 桌面歌词视图（独立透明窗口，外窗口由 main 设为 Transparent）。
//
// 视图本身不画底色、不放关闭按钮：关闭/拖动/置顶由 main 处理。当前行
// 大字号居中，下一行小字暗色；播放中每 100ms 刷新，未播放时 500ms。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// DesktopLyricsView 返回桌面歌词窗口的视图。
func DesktopLyricsView(s *Shell) func(c *ui.Context) { return s.desktopLyricsView }

func (s *Shell) desktopLyricsView(c *ui.Context) {
	s.pal = s.applyTheme(c)
	t := c.Theme()
	s.syncQueueCurrent()
	s.ensureLyrics()

	// 根节点必须显式透明：ui 的根默认画主题背景，会把窗口填成实心色块
	// （外窗口的 Transparent 只清窗口自身背景，不接管视图）。
	c.Root().Background(ui.Transparent)

	pos := time.Duration(0)
	playing := false
	if s.player != nil {
		pos = s.player.Position()
		playing = s.player.Playing()
	}
	line, next, ok := s.CurrentLyricLine(pos)
	sung, unsung, hasWords, _ := s.CurrentLyricHighlight(pos)

	// 窗口透明，文字要压在任何壁纸上：深色主题白字 + 黑晕，浅色主题反相。
	lineColor := ui.RGBA(255, 255, 255, 0.96)
	nextColor := ui.RGBA(255, 255, 255, 0.6)
	shadowColor := ui.RGBA(0, 0, 0, 0.6)
	if !t.Dark {
		lineColor = ui.RGBA(16, 16, 16, 0.95)
		nextColor = ui.RGBA(40, 40, 40, 0.6)
		shadowColor = ui.RGBA(255, 255, 255, 0.75)
	}
	if col, ok := lyricSkinLineColor(s.lyricSkin, t.Dark); ok {
		lineColor = col
	}

	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		size := float32(s.desktopLyricSize)
		if size <= 0 {
			size = 30
		}
		nextSize := size * 0.5
		// 歌词区：整块可拖动（无边框窗口靠它移动）。
		ui.Column(c).Grow(1).Fill().Justify(ui.Center).AlignItems(ui.Center).
			Padding(10, 18).Gap(8).DragWindow().Children(func() {
			switch {
			case !s.hasPlaying:
				ui.Text(c, "未在播放").FontSize(TitleSize).TextColor(nextColor).
					TextShadow(0, 2, 10, shadowColor)
			case !ok:
				ui.Text(c, "还没有歌词").FontSize(TitleSize).TextColor(nextColor).
					TextShadow(0, 2, 10, shadowColor)
			default:
				if !hasWords {
					// 没有逐字片段（纯 LRC）：整行大字高亮，与旧行为一致。
					ui.Text(c, line).FontSize(size).Bold().TextAlign(ui.Center).MaxLines(2).
						TextColor(lineColor).TextShadow(0, 2, 10, shadowColor)
				} else {
					// 有逐字片段：已唱的字实色加粗，未唱的字暗色。
					ui.RichText(c,
						ui.Span{Text: sung, Weight: 700, Color: lineColor, Shadow: ui.NewTextShadow(0, 2, 10, shadowColor)},
						ui.Span{Text: unsung, Color: nextColor, Shadow: ui.NewTextShadow(0, 2, 10, shadowColor)},
					).FontSize(size).TextAlign(ui.Center).MaxLines(2)
				}
				if next != "" {
					ui.Text(c, next).FontSize(nextSize).TextAlign(ui.Center).MaxLines(1).
						TextColor(nextColor).TextShadow(0, 2, 8, shadowColor)
				}
			}
		})

		// 关闭按钮贴右边缘：用无底色的文字，避免透明窗口上出现一个实心块。
		ui.Column(c).Width(32).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "×").FontSize(SectionSize).TextColor(nextColor).
				TextShadow(0, 1, 6, shadowColor).
				OnClick(func() { s.toggleDesktopLyrics() })
		})
	})

	if playing {
		c.After(100 * time.Millisecond)
	} else {
		c.After(500 * time.Millisecond)
	}
	c.Invalidate()
}
