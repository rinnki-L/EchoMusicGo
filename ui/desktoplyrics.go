package ui

// 桌面歌词视图（独立透明窗口，外窗口由 main 设为 Transparent / Frameless）。
//
// 整窗一层 Cloudy 卡片表面；悬停时浮出一条工具条，歌词区整块可拖动。四边
// 四角自带 8/16px 命中区做缩放，锁定后隐藏工具条与抓手、鼠标穿透。

import (
	"fmt"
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
	// 设置页的「重置」不能从主窗线程直接改这扇窗的尺寸；置位后在这里执行。
	if s.desktopLyricReset {
		s.desktopLyricReset = false
		if reset := s.deps.ResetDesktopLyricWindow; reset != nil {
			w, h := reset()
			s.SetDesktopLyricWindowSize(w, h)
		}
	}

	// 根节点必须显式透明：ui 的根默认画主题背景，会把窗口填成实心色块。
	c.Root().Background(ui.Transparent)

	pos := time.Duration(0)
	playing := false
	if s.player != nil {
		pos = s.player.Position()
		playing = s.player.Playing()
	}
	line, next, ok := s.CurrentLyricLine(pos)
	sung, unsung, hasWords, _ := s.CurrentLyricHighlight(pos)

	hovered := c.Root().Hovered()
	locked := s.desktopLyricLocked

	// 整窗一层 paneSurface：深色 rest .62、hover .86；浅色 .58；圆角 14。
	// 不加外阴影：layer 窗画不出边界外，主界面设置卡片本身也无阴影。
	pane := s.paneSurface(ui.Box(c).Fill(), CardRadius, s.pal.dark && hovered)
	pane = pane.Border(0.5, t.Border)
	if locked {
		pane = pane.Border(1, t.Accent.Alpha(0.35))
	}
	pane.Children(func() {
		s.desktopLyricBody(c, line, next, ok, sung, unsung, hasWords, playing)
		s.desktopLyricToolbar(c, hovered, locked, playing)
		if !locked {
			s.desktopLyricResizeHandles(c)
		}
		s.cloudyMenu(c)
		if !s.desktopLyricLockNotice.IsZero() && c.Now().Before(s.desktopLyricLockNotice) {
			s.desktopLyricLockToast(c)
		}
	})

	if playing {
		c.After(100 * time.Millisecond)
	} else {
		c.After(500 * time.Millisecond)
	}
	// 锁定提示最多 1.6s，期间按 100ms 刷新，及时消失。
	if !s.desktopLyricLockNotice.IsZero() && c.Now().Before(s.desktopLyricLockNotice) {
		c.After(100 * time.Millisecond)
	}
	c.Invalidate()
}

// desktopLyricBody 是歌词区：整块可拖动（工具条以下），拖区里不放可点元素。
func (s *Shell) desktopLyricBody(c *ui.Context, line, next string, ok bool, sung, unsung string, hasWords, playing bool) {
	t := c.Theme()
	lineColor := ui.RGBA(255, 255, 255, 0.96)
	nextColor := ui.RGBA(255, 255, 255, 0.60)
	if !t.Dark {
		lineColor = ui.RGBA(16, 16, 16, 0.95)
		nextColor = ui.RGBA(40, 40, 40, 0.60)
	}
	if sung, unplayed, ok := lyricSkinLineColors(s.lyricSkin, t.Dark); ok {
		lineColor, nextColor = sung, unplayed
	} else if s.lyricSkin == "cover" && s.hasPlaying && s.covers != nil {
		// 跟随封面：与主题的封面强调色同源，已唱/未唱同一色相不同明度。
		if accent, ok := s.covers.accent(s.nowPlaying.CoverURL); ok {
			lineColor = accent
			nextColor = accent.Alpha(0.60)
		}
	}

	size := float32(s.desktopLyricSize)
	if size <= 0 {
		size = 30
	}
	if size < 16 {
		size = 16
	}
	if size > 72 {
		size = 72
	}
	nextSize := max(BodySize, size*0.42)
	if nextSize > 20 {
		nextSize = 20
	}

	body := ui.Column(c).Grow(1).Fill().Justify(ui.Center).AlignItems(ui.Center).
		Padding(10, 18).Gap(6)
	if !s.desktopLyricLocked {
		body = body.DragWindow()
	}
	body.Children(func() {
		switch {
		case !s.hasPlaying:
			ui.Text(c, "未在播放").FontSize(20).FontWeight(500).TextColor(nextColor)
		case !ok:
			ui.Text(c, "还没有歌词").FontSize(20).FontWeight(500).TextColor(nextColor)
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
				txt := ui.Text(c, line).FontSize(size).FontWeight(weight).TextAlign(align).
					MaxLines(2).LineHeight(1.25).FillWidth().TextColor(lineColor)
				if s.desktopLyricBold {
					txt = txt.Bold()
				}
			} else {
				// 有逐字片段：已唱的字实色加粗，未唱的字暗色。
				ui.RichText(c,
					ui.Span{Text: sung, Weight: weight, Color: lineColor},
					ui.Span{Text: unsung, Weight: weight, Color: nextColor},
				).FontSize(size).TextAlign(align).MaxLines(2).LineHeight(1.25).FillWidth()
			}
			if next != "" && s.desktopLyricNextLine {
				ui.Text(c, next).FontSize(nextSize).TextAlign(align).MaxLines(1).
					LineHeight(1.25).FillWidth().TextColor(nextColor)
			}
		}
	})
}

// desktopLyricToolbar 是悬停工具条：绝对定位 top 8 / left 12 / right 12，高 36。
// 只在 hovered && !locked 时淡入（150ms）；不展示歌名；窄窗把粗体/对齐/
// 下一行收进 ⋯ 菜单。
func (s *Shell) desktopLyricToolbar(c *ui.Context, hovered, locked, playing bool) {
	t := c.Theme()
	w, _ := c.Size()
	narrow := w < 520

	bar := ui.Row(c).Absolute().Left(12).Right(12).Top(8).Height(36).
		AlignItems(ui.Center).Gap(8)
	target := float32(0)
	if hovered && !locked {
		target = 1
	}
	bar = bar.Opacity(bar.AnimateTo("opacity", target, motionAnim(motionHover)))
	bar.Children(func() {
		// 左段：上一首 / 播放暂停 / 下一首，34×34 圆形；播放键 accent 底。
		// 工具条不再展示歌名，控件从左右两端重新配平。
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if playerTransportButton(c, iconPrev, "上一首", "上一首").Clicked() {
				s.prevSong()
			}
			if accentPlayButton(c, playing, 34).Clicked() {
				s.togglePlay()
			}
			if playerTransportButton(c, iconNext, "下一首", "下一首").Clicked() {
				s.nextSong()
			}
		})
		ui.Box(c).Grow(1).Basis(0)

		// 右段：A− / A+、配色、下一行、粗体、对齐、锁定、关闭。
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			s.desktopLyricTextButton(c, "A−", "缩小字号", func() { s.desktopLyricAdjustSize(-2) })
			s.desktopLyricTextButton(c, "A+", "放大字号", func() { s.desktopLyricAdjustSize(2) })
			s.desktopLyricIconButton(c, iconLyricPalette, "配色·"+lyricSkinLabel(s.lyricSkin),
				"切换歌词配色", false, func() { s.desktopLyricCycleSkin() })
			if !narrow {
				s.desktopLyricIconButton(c, iconNextLine, "下一行", "显示/隐藏下一行预览",
					s.desktopLyricNextLine, func() {
						s.setDesktopLyricStyle(!s.desktopLyricNextLine, s.desktopLyricBold, s.desktopLyricAlign)
					})
				s.desktopLyricIconButton(c, iconBold, "粗体", "加粗歌词",
					s.desktopLyricBold, func() {
						s.setDesktopLyricStyle(s.desktopLyricNextLine, !s.desktopLyricBold, s.desktopLyricAlign)
					})
				s.desktopLyricIconButton(c, lyricAlignIcon(s.desktopLyricAlign), "对齐", "切换对齐方式",
					false, func() {
						s.setDesktopLyricStyle(s.desktopLyricNextLine, s.desktopLyricBold, (s.desktopLyricAlign+1)%3)
					})
			} else {
				more := ui.ButtonBase(c).Width(32).Height(32).Padding(0).Radius(RadiusSmall).
					Label("更多").Tooltip("更多调节")
				if more.Hovered() {
					more = more.Background(ui.RGBA(128, 128, 128, 0.14))
				}
				more = more.Children(func() {
					ui.Icon(c, iconMore).Size(16, 16).TextColor(t.TextMuted)
				})
				if more.Clicked() {
					bd := more.Bounds()
					s.openCloudyMenu(bd.X, bd.Y+bd.H, []cloudyMenuItem{
						{Label: desktopLyricCheckLabel("下一行", s.desktopLyricNextLine), Do: func() {
							s.setDesktopLyricStyle(!s.desktopLyricNextLine, s.desktopLyricBold, s.desktopLyricAlign)
						}},
						{Label: desktopLyricCheckLabel("粗体", s.desktopLyricBold), Do: func() {
							s.setDesktopLyricStyle(s.desktopLyricNextLine, !s.desktopLyricBold, s.desktopLyricAlign)
						}},
						{Label: "对齐·" + desktopLyricAlignLabel(s.desktopLyricAlign), Do: func() {
							s.setDesktopLyricStyle(s.desktopLyricNextLine, s.desktopLyricBold, (s.desktopLyricAlign+1)%3)
						}},
					})
				}
			}
			if !locked {
				s.desktopLyricIconButton(c, iconLyricLock, "锁定", "锁定（鼠标穿透）", false, func() {
					s.desktopLyricLockNotice = c.Now().Add(1600 * time.Millisecond)
					s.setDesktopLyricLocked(true)
				})
			}
			s.desktopLyricCloseButton(c)
		})
	})
}

func desktopLyricCheckLabel(label string, on bool) string {
	if on {
		return "✓" + label
	}
	return label
}

func desktopLyricAlignLabel(align int) string {
	switch align {
	case 1:
		return "左"
	case 2:
		return "右"
	}
	return "中"
}

// desktopLyricTextButton 是工具条上的文字小胶囊：32×32 圆角 8，字号 12。
func (s *Shell) desktopLyricTextButton(c *ui.Context, text, tip string, do func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Width(32).Height(32).Padding(0).Radius(RadiusSmall).
		Label(text).Tooltip(tip)
	if b.Hovered() {
		b = b.Background(ui.RGBA(128, 128, 128, 0.14))
	}
	if do != nil {
		b = b.OnClick(do)
	}
	b.Children(func() {
		ui.Text(c, text).FontSize(12).FontWeight(500).SingleLine().TextColor(t.TextMuted)
	})
}

// desktopLyricIconButton 是工具条上的图标按钮：32×32 圆角 8；active 用
// accent.Alpha(.12) 底 + accent 字。
func (s *Shell) desktopLyricIconButton(c *ui.Context, icon *ui.SVG, label, tip string, active bool, do func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Width(32).Height(32).Padding(0).Radius(RadiusSmall).
		Label(label).Tooltip(tip)
	ink := t.TextMuted
	if active {
		b = b.Background(t.Accent.Alpha(0.12))
		ink = t.Accent
	} else if b.Hovered() {
		b = b.Background(ui.RGBA(128, 128, 128, 0.14))
		ink = t.Text
	}
	if do != nil {
		b = b.OnClick(do)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(ink)
	})
}

// desktopLyricCloseButton 是工具条右端的关闭：28×28 圆角 8、图标 16。
func (s *Shell) desktopLyricCloseButton(c *ui.Context) {
	t := c.Theme()
	b := ui.ButtonBase(c).Width(28).Height(28).Padding(0).Radius(RadiusSmall).
		Label("关闭桌面歌词").Tooltip("关闭桌面歌词")
	if b.Hovered() {
		b = b.Background(t.Danger)
	}
	b.Children(func() {
		ui.Icon(c, iconClose).Size(16, 16).TextColor(t.TextMuted)
	})
	if b.Clicked() {
		s.toggleDesktopLyrics()
	}
}

// desktopLyricLockToast 是锁定后 1.6s 的居中胶囊提示。
func (s *Shell) desktopLyricLockToast(c *ui.Context) {
	t := c.Theme()
	ui.Overlay(c, func() {
		ui.Column(c).Fill().Justify(ui.End).AlignItems(ui.Center).Padding(0, 0, 14, 0).
			Children(func() {
				ui.Row(c).Padding(6, 14).Radius(999).
					Background(t.Surface).Border(0.5, t.Border).
					Children(func() {
						ui.Text(c, "已锁定 · 从托盘或快捷键解锁").FontSize(12.5).
							TextColor(t.TextMuted).SingleLine()
					})
			})
	})
}

// 缩放方向位。
const (
	lyricResizeTop = 1 << iota
	lyricResizeBottom
	lyricResizeLeft
	lyricResizeRight
)

// desktopLyricResizeHandles 画 8px 边 / 16px 角命中区；命中区里没有可点元素，
// 只有 Dragged/Cursor，所以不会与歌词区 DragWindow 抢。
func (s *Shell) desktopLyricResizeHandles(c *ui.Context) {
	for _, dir := range []int{
		lyricResizeTop, lyricResizeBottom, lyricResizeLeft, lyricResizeRight,
		lyricResizeTop | lyricResizeLeft, lyricResizeTop | lyricResizeRight,
		lyricResizeBottom | lyricResizeLeft, lyricResizeBottom | lyricResizeRight,
	} {
		s.desktopLyricResizeHandle(c, dir)
	}
}

func (s *Shell) desktopLyricResizeHandle(c *ui.Context, dir int) {
	const edge, corner = float32(8), float32(16)
	var h ui.Element
	box := ui.Box(c).Label("调整窗口大小")
	switch dir {
	case lyricResizeTop:
		box = box.Absolute().Top(0).Left(0).Right(0).Height(edge)
	case lyricResizeBottom:
		box = box.Absolute().Bottom(0).Left(0).Right(0).Height(edge)
	case lyricResizeLeft:
		box = box.Absolute().Left(0).Top(0).Bottom(0).Width(edge)
	case lyricResizeRight:
		box = box.Absolute().Right(0).Top(0).Bottom(0).Width(edge)
	case lyricResizeTop | lyricResizeLeft:
		box = box.Absolute().Top(0).Left(0).Size(corner, corner)
	case lyricResizeTop | lyricResizeRight:
		box = box.Absolute().Top(0).Right(0).Size(corner, corner)
	case lyricResizeBottom | lyricResizeLeft:
		box = box.Absolute().Bottom(0).Left(0).Size(corner, corner)
	case lyricResizeBottom | lyricResizeRight:
		box = box.Absolute().Bottom(0).Right(0).Size(corner, corner)
	}
	h = box.Cursor(lyricResizeCursor(dir))
	dx, dy, dragged := h.Dragged()
	if dragged {
		if !s.desktopLyricResizing {
			s.desktopLyricResizing = true
			s.desktopLyricResizeDir = dir
		}
		s.desktopLyricResizeBy(c, dir, dx, dy)
		return
	}
	if s.desktopLyricResizing && s.desktopLyricResizeDir == dir {
		s.desktopLyricResizing = false
		s.desktopLyricResizeDir = 0
		s.saveDesktopLyricGeometry(c)
	}
}

func lyricResizeCursor(dir int) ui.Cursor {
	switch dir {
	case lyricResizeTop, lyricResizeBottom:
		return ui.CursorResizeNS
	case lyricResizeLeft, lyricResizeRight:
		return ui.CursorResizeEW
	case lyricResizeTop | lyricResizeLeft, lyricResizeBottom | lyricResizeRight:
		return ui.CursorResizeNWSE
	default:
		return ui.CursorResizeNESW
	}
}

// desktopLyricResizeBy 逐帧应用拖动增量：左/上边同时改位置与尺寸，右/下只改尺寸。
func (s *Shell) desktopLyricResizeBy(c *ui.Context, dir int, dx, dy float32) {
	w, h := c.Size()
	x, y := 0, 0
	if pos := s.deps.DesktopLyricPosition; pos != nil {
		x, y = pos()
	}
	nx, ny, nw, nh := lyricWindowGeometry(x, y, int(w+0.5), int(h+0.5), dir, dx, dy)
	if nx != x || ny != y {
		if move := s.deps.MoveDesktopLyrics; move != nil {
			move(nx, ny)
		}
	}
	if nw != int(w+0.5) || nh != int(h+0.5) {
		if resize := s.deps.ResizeDesktopLyrics; resize != nil {
			resize(nw, nh)
		}
	}
}

// lyricWindowGeometry 是纯函数：左/上边同时改位置与尺寸，右/下只改尺寸。
func lyricWindowGeometry(x, y, w, h, dir int, dx, dy float32) (int, int, int, int) {
	nw, nh := w, h
	if dir&lyricResizeLeft != 0 {
		nw = int(float32(w) - dx + 0.5)
	}
	if dir&lyricResizeRight != 0 {
		nw = int(float32(w) + dx + 0.5)
	}
	if dir&lyricResizeTop != 0 {
		nh = int(float32(h) - dy + 0.5)
	}
	if dir&lyricResizeBottom != 0 {
		nh = int(float32(h) + dy + 0.5)
	}
	nw, nh = clampLyricSize(nw, nh)
	nx, ny := x, y
	if dir&lyricResizeLeft != 0 {
		nx = x + (w - nw)
	}
	if dir&lyricResizeTop != 0 {
		ny = y + (h - nh)
	}
	return nx, ny, nw, nh
}

// saveDesktopLyricGeometry 在松手时把位置与尺寸落盘。
func (s *Shell) saveDesktopLyricGeometry(c *ui.Context) {
	w, h := c.Size()
	x, y := 0, 0
	if pos := s.deps.DesktopLyricPosition; pos != nil {
		x, y = pos()
	}
	// c.Size 在松手那一帧可能还是上一帧的尺寸（GTK configure 异步）；
	// 窗口自己报的尺寸才是最终落盘值。
	if size := s.deps.DesktopLyricSize; size != nil {
		if aw, ah := size(); aw > 0 && ah > 0 {
			w, h = float32(aw), float32(ah)
		}
	}
	s.desktopLyricWidth = int(w + 0.5)
	s.desktopLyricHeight = int(h + 0.5)
	if save := s.deps.SaveDesktopLyricWindow; save != nil {
		if err := save(x, y, s.desktopLyricWidth, s.desktopLyricHeight); err != nil {
			log.Printf("ui: 保存桌面歌词窗口位置失败: %v", err)
		}
	}
	s.refresh()
}

// clampLyricSize 收敛窗口尺寸到 360..1600 × 96..600。
func clampLyricSize(w, h int) (int, int) {
	if w < 360 {
		w = 360
	}
	if w > 1600 {
		w = 1600
	}
	if h < 96 {
		h = 96
	}
	if h > 600 {
		h = 600
	}
	return w, h
}

// lyricWindowSizeAfterDrag 把当前尺寸加上拖动增量并收敛到 360..1600 / 96..600。
func lyricWindowSizeAfterDrag(w, h, dx, dy float32) (int, int) {
	return clampLyricSize(int(w+dx+0.5), int(h+dy+0.5))
}

// DesktopLyricUnlockHandle 是仅非 Wayland 建立的 32×32 悬浮解锁把手内容：
// 点一下即解锁桌面歌词（上游 FloatingPlayerController 也是 !wayland() 才启用）。
func DesktopLyricUnlockHandle(s *Shell) func(c *ui.Context) { return s.desktopLyricUnlockView }

func (s *Shell) desktopLyricUnlockView(c *ui.Context) {
	t := c.Theme()
	c.Root().Background(ui.Transparent)
	btn := ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).
		Radius(RadiusSmall).Background(t.Accent).Label("解锁桌面歌词").Tooltip("解锁桌面歌词").
		OnClick(func() { s.setDesktopLyricLocked(false) })
	btn.Children(func() {
		ui.Icon(c, iconLyricUnlock).Size(16, 16).TextColor(t.AccentText)
	})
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

// desktopLyricAdjustSize 调整浮窗主行字号并落盘；范围 16..72。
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
	if save := s.deps.SaveDesktopLyricSize; save != nil {
		if err := save(size); err != nil {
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

// setDesktopLyricLocked 应用锁定（鼠标穿透）并落盘；由工具条、设置页与
// 托盘/快捷键共用同一入口。
func (s *Shell) setDesktopLyricLocked(on bool) {
	s.desktopLyricLocked = on
	set := s.deps.SetDesktopLyricLock
	if set != nil {
		if err := set(on); err != nil {
			log.Printf("ui: 保存桌面歌词锁定失败: %v", err)
			s.notice = "保存桌面歌词锁定失败：" + briefReason(err)
		}
	}
	s.refresh()
}

// SetDesktopLyricLockedState 由 main 在托盘/快捷键/重建窗口后同步界面状态，
// 只改界面副本，不再回调 deps（避免重复落盘）。
func (s *Shell) SetDesktopLyricLockedState(on bool) {
	s.desktopLyricLocked = on
	s.refresh()
}

// SetDesktopLyricWindowSize 由 main 在启动/重置后同步设置页显示的尺寸。
func (s *Shell) SetDesktopLyricWindowSize(w, h int) {
	if w <= 0 {
		w = desktopLyricDefaultWidth
	}
	if h <= 0 {
		h = desktopLyricDefaultHeight
	}
	s.desktopLyricWidth = w
	s.desktopLyricHeight = h
	s.refresh()
}

// resetDesktopLyricWindow 由设置页「重置」调用：置位，等浮窗下一帧自己执行。
func (s *Shell) resetDesktopLyricWindow() {
	s.desktopLyricReset = true
	s.SetDesktopLyricWindowSize(desktopLyricDefaultWidth, desktopLyricDefaultHeight)
}

func desktopLyricSizeLabel(w, h int) string {
	if w <= 0 {
		w = desktopLyricDefaultWidth
	}
	if h <= 0 {
		h = desktopLyricDefaultHeight
	}
	return fmt.Sprintf("%d × %d", w, h)
}

// 桌面歌词工具条图标（24×24 viewBox，与全仓同一套描边）。
var (
	iconLyricPalette = iconSVG(`<circle cx="12" cy="12" r="9"/>` +
		`<circle cx="8.5" cy="9" r="1.2" fill="currentColor" stroke="none"/>` +
		`<circle cx="15.5" cy="9" r="1.2" fill="currentColor" stroke="none"/>` +
		`<circle cx="12" cy="15.5" r="1.2" fill="currentColor" stroke="none"/>`)
	iconNextLine  = iconSVG(`<path d="M4 8h16M4 14h10"/>`)
	iconBold      = iconSVG(`<path d="M7 4h6a4 4 0 0 1 0 8H7z"/><path d="M7 12h7a4 4 0 0 1 0 8H7z"/>`)
	iconLyricLock = iconSVG(`<rect x="5" y="10" width="14" height="10" rx="2"/>` +
		`<path d="M8 10V7a4 4 0 0 1 8 0v3"/>`)
	iconLyricUnlock = iconSVG(`<rect x="5" y="10" width="14" height="10" rx="2"/>` +
		`<path d="M8 10V7a4 4 0 0 1 7.5-1.5"/>`)
	iconAlignL = iconSVG(`<path d="M4 6h16M4 12h10M4 18h16"/>`)
	iconAlignC = iconSVG(`<path d="M4 6h16M7 12h10M4 18h16"/>`)
	iconAlignR = iconSVG(`<path d="M4 6h16M10 12h10M4 18h16"/>`)
)

func lyricAlignIcon(align int) *ui.SVG {
	switch align {
	case 1:
		return iconAlignL
	case 2:
		return iconAlignR
	}
	return iconAlignC
}

const (
	desktopLyricDefaultWidth  = 900
	desktopLyricDefaultHeight = 160
)
