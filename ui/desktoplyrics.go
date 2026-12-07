package ui

// 桌面歌词视图（独立透明窗口，外窗口由 main 设为 Transparent）。
//
// 视图本身不画底色、不放关闭按钮：关闭/拖动/置顶由 main 处理。当前行
// 大字号居中，下一行小字暗色；播放中每 100ms 刷新，未播放时 500ms。

import (
	"log"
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

	ui.Overlay(c, func() {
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
					align := ui.Center
					switch s.desktopLyricAlign {
					case 1:
						align = ui.Start
					case 2:
						align = ui.End
					}
					weight := 400
					if s.desktopLyricBold {
						weight = 700
					}
					if !hasWords {
						// 没有逐字片段（纯 LRC）：整行大字高亮，与旧行为一致。
						txt := ui.Text(c, line).FontSize(size).TextAlign(align).MaxLines(2).
							TextColor(lineColor).TextShadow(0, 2, 10, shadowColor)
						if s.desktopLyricBold {
							txt = txt.Bold()
						}
					} else {
						// 有逐字片段：已唱的字实色加粗，未唱的字暗色。
						ui.RichText(c,
							ui.Span{Text: sung, Weight: weight, Color: lineColor, Shadow: ui.NewTextShadow(0, 2, 10, shadowColor)},
							ui.Span{Text: unsung, Weight: weight, Color: nextColor, Shadow: ui.NewTextShadow(0, 2, 10, shadowColor)},
						).FontSize(size).TextAlign(align).MaxLines(2)
					}
					if next != "" && s.desktopLyricNextLine {
						ui.Text(c, next).FontSize(nextSize).TextAlign(align).MaxLines(1).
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
		// 浮窗自身的调节条：字号增减、歌词配色、播放/暂停。
		s.desktopLyricControls(c, nextColor)
		s.desktopLyricResizeGrip(c, nextColor)
	})

	if playing {
		c.After(100 * time.Millisecond)
	} else {
		c.After(500 * time.Millisecond)
	}
	c.Invalidate()
}

// desktopLyricControls 是浮窗左上角的调节条：字号、配色与播放/暂停。
// 半透明黑底 + 白字，压在任何壁纸上都能看清；不拦截歌词区的拖动（不在拖动区内）。
func (s *Shell) desktopLyricControls(c *ui.Context, ink ui.Color) {
	bar := ui.Row(c).Absolute().Left(10).Top(6).Height(34).Padding(2, 10).
		Gap(4).Radius(17).Background(ui.RGBA(18, 18, 18, 0.46)).
		Border(0.5, ui.RGBA(255, 255, 255, 0.16)).AlignItems(ui.Center)
	bar.Children(func() {
		desktopLyricBarIcon(c, iconPrev, "上一首", ink, func() { s.prevSong() })
		playLabel, playIcon := "播放", iconPlay
		if s.npPlaying() {
			playLabel, playIcon = "暂停", iconPause
		}
		desktopLyricBarIcon(c, playIcon, playLabel, ink, func() { s.togglePlay() })
		desktopLyricBarIcon(c, iconNext, "下一首", ink, func() { s.nextSong() })
		desktopLyricBarButton(c, "A−", "缩小字号", ink, func() { s.desktopLyricAdjustSize(-2) })
		desktopLyricBarButton(c, "A+", "放大字号", ink, func() { s.desktopLyricAdjustSize(2) })
		nextLabel := "下一行"
		if s.desktopLyricNextLine {
			nextLabel = "✓下一行"
		}
		desktopLyricBarButton(c, nextLabel, "显示/隐藏下一行预览", ink, func() {
			s.setDesktopLyricStyle(!s.desktopLyricNextLine, s.desktopLyricBold, s.desktopLyricAlign)
		})
		boldLabel := "粗体"
		if s.desktopLyricBold {
			boldLabel = "✓粗体"
		}
		desktopLyricBarButton(c, boldLabel, "加粗歌词", ink, func() {
			s.setDesktopLyricStyle(s.desktopLyricNextLine, !s.desktopLyricBold, s.desktopLyricAlign)
		})
		alignLabel := "对齐·中"
		switch s.desktopLyricAlign {
		case 1:
			alignLabel = "对齐·左"
		case 2:
			alignLabel = "对齐·右"
		}
		desktopLyricBarButton(c, alignLabel, "切换对齐方式", ink, func() {
			s.setDesktopLyricStyle(s.desktopLyricNextLine, s.desktopLyricBold, (s.desktopLyricAlign+1)%3)
		})
		desktopLyricBarButton(c, "配色·"+lyricSkinLabel(s.lyricSkin), "切换歌词配色", ink, func() { s.desktopLyricCycleSkin() })
	})
}

// desktopLyricBarButton 是调节条上的文字小胶囊；hover 提亮。
func desktopLyricBarButton(c *ui.Context, text, tip string, ink ui.Color, do func()) {
	b := ui.ButtonBase(c).Height(26).Padding(0, 8).Radius(13).
		Label(text).Tooltip(tip)
	if b.Hovered() {
		b = b.Background(ui.RGBA(255, 255, 255, 0.18))
	}
	if do != nil {
		b = b.OnClick(do)
	}
	b.Children(func() {
		ui.Text(c, text).FontSize(12).FontWeight(500).SingleLine().TextColor(ink)
	})
}

// desktopLyricBarIcon 是调节条上的小图标按钮（上一首/下一首）。
func desktopLyricBarIcon(c *ui.Context, icon *ui.SVG, tip string, ink ui.Color, do func()) {
	b := ui.ButtonBase(c).Size(26, 26).Radius(13).Label(tip).Tooltip(tip)
	if b.Hovered() {
		b = b.Background(ui.RGBA(255, 255, 255, 0.18))
	}
	if do != nil {
		b = b.OnClick(do)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(ink)
	})
}

// lyricWindowSizeAfterDrag 把当前尺寸加上拖动增量并收敛到 320..1600 / 120..600。
func lyricWindowSizeAfterDrag(w, h, dx, dy float32) (int, int) {
	nw := int(w + dx + 0.5)
	nh := int(h + dy + 0.5)
	if nw < 320 {
		nw = 320
	}
	if nw > 1600 {
		nw = 1600
	}
	if nh < 160 {
		nh = 160
	}
	if nh > 600 {
		nh = 600
	}
	return nw, nh
}

// desktopLyricResizeGrip 是右下角的拖动缩放柄：拖动改窗口尺寸，松手落盘。
func (s *Shell) desktopLyricResizeGrip(c *ui.Context, ink ui.Color) {
	grip := ui.Box(c).Absolute().Right(4).Bottom(4).Size(20, 20).
		Radius(6).Label("拖动调整桌面歌词大小").Tooltip("拖动调整大小")
	if grip.Hovered() {
		grip = grip.Background(ui.RGBA(255, 255, 255, 0.14))
	}
	grip.Draw(func(p *ui.Painter, r ui.Rect) {
		col := ink.Alpha(0.7)
		for i := 0; i < 3; i++ {
			off := float32(6 + i*4)
			p.Stroke(ui.Rect{X: r.X + off, Y: r.Y + r.H - 6, W: r.W - off - 6, H: 0}, col, 0, 1)
			p.Stroke(ui.Rect{X: r.X + r.W - 6, Y: r.Y + off, W: 0, H: r.H - off - 6}, col, 0, 1)
		}
	})
	dx, dy, dragged := grip.Dragged()
	if dragged {
		w, h := c.Size()
		nw, nh := lyricWindowSizeAfterDrag(w, h, dx, dy)
		s.desktopLyricResizing = true
		if s.deps.ResizeDesktopLyrics != nil {
			s.deps.ResizeDesktopLyrics(nw, nh)
		}
		return
	}
	if s.desktopLyricResizing {
		s.desktopLyricResizing = false
		if s.deps.SaveDesktopLyricWindowSize != nil {
			w, h := c.Size()
			s.deps.SaveDesktopLyricWindowSize(int(w+0.5), int(h+0.5))
		}
	}
}

// setDesktopLyricStyle 应用并保存下一行预览/加粗/对齐。
func (s *Shell) setDesktopLyricStyle(nextLine, bold bool, align int) {
	if align < 0 || align > 2 {
		align = 0
	}
	s.desktopLyricNextLine = nextLine
	s.desktopLyricBold = bold
	s.desktopLyricAlign = align
	if save := s.deps.SaveDesktopLyricStyle; save != nil {
		if err := save(nextLine, bold, align); err != nil {
			log.Printf("ui: 保存桌面歌词样式失败: %v", err)
		}
	}
	s.refresh()
}

// desktopLyricAdjustSize 调整浮窗主行字号并落盘；范围与设置页滑块一致 16..72。
func (s *Shell) desktopLyricAdjustSize(delta int) {
	size := s.desktopLyricSize
	if size <= 0 {
		size = 30
	}
	size += delta
	if size < 16 {
		size = 16
	}
	if size > 72 {
		size = 72
	}
	if size == s.desktopLyricSize {
		return
	}
	s.desktopLyricSize = size
	if s.deps.SaveDesktopLyricSize != nil {
		if err := s.deps.SaveDesktopLyricSize(size); err != nil {
			log.Printf("ui: 保存桌面歌词字号失败: %v", err)
		}
	}
	s.refresh()
}

// desktopLyricCycleSkin 按顺序切换到下一档歌词配色。
func (s *Shell) desktopLyricCycleSkin() {
	next := (lyricSkinIndex(s.lyricSkin) + 1) % len(lyricSkins)
	s.chooseLyricSkin(lyricSkins[next].key)
}
