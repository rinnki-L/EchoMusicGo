package ui

// 桌面歌词视图（独立透明窗口，外窗口由 main 设为 Transparent / Frameless）。
//
// 整窗一层 Cloudy 卡片表面；悬停时浮出一条工具条，歌词区整块可拖动。四边
// 四角自带 8/16px 命中区做缩放，锁定后隐藏工具条与抓手、鼠标穿透。

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// DesktopLyricsView 返回桌面歌词窗口的视图。
func DesktopLyricsView(s *Shell) func(c *ui.Context) { return s.desktopLyricsView }

func (s *Shell) desktopLyricsView(c *ui.Context) {
	defer s.updateGate.frame()()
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
	translation := s.CurrentLyricTranslation(pos)
	romanization := s.CurrentLyricRomanization(pos)
	sung, unsung, hasWords, _ := s.CurrentLyricHighlight(pos)
	lineIdx := s.lyricIndexAt(pos)
	s.updateDesktopLyricAltAnim(c, lineIdx)

	hovered := c.Root().Hovered()
	// 截图用例在没有真实指针的离屏窗口里强制显示工具条；正常运行无此环境变量。
	if os.Getenv("ECHO_LYRIC_FORCE_HOVER") != "" {
		hovered = true
	}
	locked := s.desktopLyricLocked
	if locked {
		s.desktopLyricMore = false
	}
	s.updateDesktopLyricToolSide(c)
	look := s.desktopLyricLookColors(t)

	// 整窗不铺底：背景样式由歌词胶囊承担；锁定不再画红框，避免和
	// Wayland 合成器的焦点边框混在一起。
	pane := ui.Box(c).Fill()
	pane.Children(func() {
		// 更多弹层打开时收起歌词，避免半透明面板后面的文字与面板叠成两层。
		if !s.desktopLyricMore {
			s.desktopLyricBody(c, look, line, next, translation, romanization, ok, lineIdx, sung, unsung, hasWords, playing)
		}
		s.desktopLyricToolbar(c, hovered, locked, playing, s.desktopLyricToolsUnder)
		if s.desktopLyricMore && !locked {
			s.desktopLyricMorePanel(c, look)
		}
		if !locked {
			s.desktopLyricResizeHandles(c)
		}
		// 桌面歌词窗只画歌词与自己的工具/更多面板，不画应用级弹层：账户菜单、
		// 歌单菜单等由主窗渲染，避免同一份菜单在两个窗口各画一遍。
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
	// 交替换行过渡按帧推进，220ms 内结束。
	if !s.desktopLyricAltAt.IsZero() && desktopLyricAltProgress(c.Now(), s.desktopLyricAltAt) < 1 {
		c.After(16 * time.Millisecond)
	}
	s.syncDesktopLyricInputRegion(c.Now())
	c.Invalidate()
}

// 背景样式：Cloudy 的五种桌面歌词形态（深/浅胶囊、两种描边、无背景）。
type desktopLyricLookDef struct {
	id, label string
}

var desktopLyricLooks = []desktopLyricLookDef{
	{id: "glass", label: "深色胶囊"},
	{id: "light", label: "浅色胶囊"},
	{id: "outline", label: "白字描边"},
	{id: "color", label: "彩色描边"},
	{id: "plain", label: "无背景"},
}

// desktopLyricLook 是一种样式的实际颜色：胶囊底、已唱、未唱、下一行与描边。
type desktopLyricLook struct {
	pill, sung, unsung, second, edge ui.Color
}

func normalizeDesktopLyricLook(id string) string {
	for _, d := range desktopLyricLooks {
		if d.id == id {
			return id
		}
	}
	return "glass"
}

func desktopLyricLookIndex(id string) int {
	id = normalizeDesktopLyricLook(id)
	for i, d := range desktopLyricLooks {
		if d.id == id {
			return i
		}
	}
	return 0
}

func desktopLyricLookLabel(id string) string {
	return desktopLyricLooks[desktopLyricLookIndex(id)].label
}

// desktopLyricLamp 是样式取色的源头：固定皮肤用皮肤色，跟随封面用封面强调
// 色，素白在深色样式用白、浅色样式用黑。
func (s *Shell) desktopLyricLamp(t *ui.Theme, darkStyle bool) ui.Color {
	white := ui.RGB(255, 255, 255)
	black := ui.RGB(0, 0, 0)
	if sung, _, ok := lyricSkinLineColors(s.lyricSkin, t.Dark); ok {
		return sung
	}
	if s.lyricSkin == "cover" && s.hasPlaying && s.covers != nil {
		if accent, ok := s.covers.accent(s.nowPlaying.CoverURL); ok {
			return accent
		}
	}
	if s.lyricSkin == "mono" {
		if darkStyle {
			return white
		}
		return black
	}
	return t.Accent
}

// desktopLyricGlassAlpha 把「液态玻璃透明度」（0..100，0=实色、100=最透）
// 映射成桌面歌词某种元素的不透明度；floor 是可读性下限，最透时仍保留。
// 五种背景样式的胶囊底/描边透明度都由此统一派生，跟随设置页的滑杆。
func desktopLyricGlassAlpha(glassOpacity int, floor float32) float32 {
	if floor < 0 {
		floor = 0
	}
	if floor > 1 {
		floor = 1
	}
	v := float32(clampGlassOpacity(glassOpacity)) / 100
	return 1 - v*(1-floor)
}

// desktopLyricLookOf 把当前皮肤色映射到五种背景样式；浅色胶囊把取色压暗，
// 保证白底上的字够黑，其余样式把取色提亮，保证在桌面背景上可读。胶囊底与
// 描边的透明度由桌面歌词当前样式各自的「可读性下限」经液态玻璃透明度派生，
// 所以拖动设置页的透明度滑杆时五种样式的底色/描边都会跟着变。
func (s *Shell) desktopLyricLookOf(t *ui.Theme, id string) desktopLyricLook {
	white := ui.RGB(255, 255, 255)
	black := ui.RGB(0, 0, 0)
	darkStyle := id != "light"
	lamp := s.desktopLyricLamp(t, darkStyle)
	switch normalizeDesktopLyricLook(id) {
	case "light":
		return desktopLyricLook{
			pill:   ui.RGBA(250, 250, 252, desktopLyricGlassAlpha(s.glassOpacity, 0.60)),
			sung:   lamp.Mix(black, 0.25),
			unsung: ui.RGBA(20, 20, 24, 0.48),
			second: ui.RGBA(20, 20, 24, 0.60),
		}
	case "outline":
		return desktopLyricLook{
			sung:   lamp.Mix(white, 0.45),
			unsung: white,
			second: white,
			edge:   ui.RGBA(0, 0, 0, desktopLyricGlassAlpha(s.glassOpacity, 0.55)),
		}
	case "color":
		return desktopLyricLook{
			sung:   lamp.Mix(black, 0.10),
			unsung: lamp.Mix(white, 0.55),
			second: lamp.Mix(black, 0.20),
			edge:   white.Alpha(desktopLyricGlassAlpha(s.glassOpacity, 0.50)),
		}
	case "plain":
		return desktopLyricLook{
			sung:   lamp.Mix(white, 0.15),
			unsung: white.Alpha(0.62),
			second: lamp.Mix(white, 0.15).Alpha(0.90),
		}
	}
	return desktopLyricLook{
		pill:   ui.RGBA(16, 16, 20, desktopLyricGlassAlpha(s.glassOpacity, 0.55)),
		sung:   lamp.Mix(white, 0.20),
		unsung: white.Alpha(0.50),
		second: white.Alpha(0.62),
	}
}

func (s *Shell) desktopLyricLookColors(t *ui.Theme) desktopLyricLook {
	return s.desktopLyricLookOf(t, s.desktopLyricLook)
}

// updateDesktopLyricToolSide 让工具胶囊始终朝向屏幕中间：窗口在上半屏时
// 工具在歌词下，下半屏时在上；跨中线 24px 才换边，避免拖动时来回跳。
func (s *Shell) updateDesktopLyricToolSide(c *ui.Context) {
	if !mygo.App.IsReady() || s.deps.DesktopLyricPosition == nil {
		return
	}
	x, y := s.deps.DesktopLyricPosition()
	w, h := c.Size()
	d := lyricDisplayAt(x+int(w)/2, y+int(h)/2)
	if d.WorkArea.Height <= 0 {
		return
	}
	s.desktopLyricToolsUnder = lyricToolsUnder(d.WorkArea.Y, d.WorkArea.Height, y, int(h+0.5), s.desktopLyricToolsUnder)
}

func lyricDisplayAt(x, y int) mygo.Display {
	if !mygo.App.IsReady() {
		return mygo.Display{}
	}
	displays := mygo.Screen.Displays()
	for _, d := range displays {
		if x >= d.Bounds.X && y >= d.Bounds.Y && x < d.Bounds.X+d.Bounds.Width && y < d.Bounds.Y+d.Bounds.Height {
			return d
		}
	}
	return mygo.Screen.PrimaryDisplay()
}

// lyricToolsUnder 是纯函数：cur=false 表示工具在上，true 表示在下。
func lyricToolsUnder(areaY, areaH, winY, winH int, cur bool) bool {
	mid := areaY + areaH/2
	at := winY + winH/2
	switch {
	case cur && at < mid+24:
		return true
	case !cur && at > mid-24:
		return false
	case at < mid:
		return true
	}
	return false
}

// desktopLyricAlignFor 把 0 中 / 1 左 / 2 右 / 3 交替 落到当前行。
func desktopLyricAlignFor(align, lineIdx int) ui.Align {
	switch align {
	case 1:
		return ui.Start
	case 2:
		return ui.End
	case 3:
		if lineIdx%2 == 1 {
			return ui.End
		}
		return ui.Start
	}
	return ui.Center
}

// updateDesktopLyricAltAnim 在交替模式下记录换行起点；上一句/下一句与
// 自动前进都会改行号，因此同一入口统一触发。普通对齐不播这段过渡。
func (s *Shell) updateDesktopLyricAltAnim(c *ui.Context, idx int) {
	if s.desktopLyricAlign != 3 {
		s.desktopLyricAltIdx = idx
		s.desktopLyricAltFrom = idx
		s.desktopLyricAltAt = time.Time{}
		return
	}
	if s.desktopLyricAltIdx == idx {
		return
	}
	from := s.desktopLyricAltIdx
	s.desktopLyricAltFrom = from
	s.desktopLyricAltIdx = idx
	if from < 0 || idx < 0 {
		s.desktopLyricAltAt = time.Time{}
		return
	}
	s.desktopLyricAltAt = c.Now()
}

const desktopLyricAltDuration = 220 * time.Millisecond

// desktopLyricAltProgress 返回 0..1 的 easeOut 进度；没有过渡或已经结束
// 时返回 1。
func desktopLyricAltProgress(now, at time.Time) float32 {
	if at.IsZero() {
		return 1
	}
	p := float32(now.Sub(at)) / float32(desktopLyricAltDuration)
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	// easeOutCubic：起步快、收尾稳，220ms 内完成。
	return 1 - (1-p)*(1-p)*(1-p)
}

// desktopLyricAlignX 是文字在可用宽度里的起点。
func desktopLyricAlignX(align ui.Align, textW, areaW float32) float32 {
	if textW > areaW {
		textW = areaW
	}
	switch align {
	case ui.Center:
		return (areaW - textW) / 2
	case ui.End:
		return areaW - textW
	}
	return 0
}

// desktopLyricSlideOffset 是过渡中的瞬时位移：k=0 时文字停在旧对齐位置，
// k=1 时回到新对齐位置；只用于交替模式下主行/副行各自朝目标移动。
func desktopLyricSlideOffset(from, to ui.Align, textW, areaW float32, k float32) float32 {
	if k >= 1 {
		return 0
	}
	return (desktopLyricAlignX(from, textW, areaW) - desktopLyricAlignX(to, textW, areaW)) * (1 - k)
}

func desktopLyricLineWidth(c *ui.Context, text string, size float32, weight int) float32 {
	if text == "" {
		return 0
	}
	w, _ := c.MeasureText(0, ui.Span{Text: text, Size: size, Weight: weight})
	return w
}

// desktopLyricWidthCache 缓存交替滑移动画期间主行/译文/下一行的测量宽度。
// 键是（文案集合/字号/粗体/窗口宽），换行或这些参数变化时才重新测量；同一行
// 的动画各帧直接复用，省掉每帧 2–3 次 MeasureText。
type desktopLyricWidthCache struct {
	valid       bool
	line        string
	translation string
	next        string
	size        float32
	nextSize    float32
	weight      int
	winW        float32
	main        float32
	trans       float32
	nextW       float32
}

// desktopLyricWidths 返回交替动画需要的三处宽度，命中缓存则不测量。
func (s *Shell) desktopLyricWidthsFor(c *ui.Context, line, translation, next string, size, nextSize float32, weight int, winW float32) (wMain, wTrans, wNext float32) {
	cache := &s.desktopLyricWidths
	if cache.valid && cache.line == line && cache.translation == translation &&
		cache.next == next && cache.size == size && cache.nextSize == nextSize &&
		cache.weight == weight && cache.winW == winW {
		return cache.main, cache.trans, cache.nextW
	}
	wMain = desktopLyricLineWidth(c, line, size, weight)
	if translation != "" {
		wTrans = desktopLyricLineWidth(c, translation, nextSize, weight)
	}
	if next != "" {
		wNext = desktopLyricLineWidth(c, next, nextSize, weight)
	}
	*cache = desktopLyricWidthCache{
		valid: true, line: line, translation: translation, next: next,
		size: size, nextSize: nextSize, weight: weight, winW: winW,
		main: wMain, trans: wTrans, nextW: wNext,
	}
	return wMain, wTrans, wNext
}

// desktopLyricShowNext 按 Cloudy 规则决定下一行：有翻译时只显示翻译，
// 打开「译+下行」后才同时追加下一行。
func desktopLyricShowNext(translation, next string, preview, nextAlways bool) bool {
	if !preview || next == "" {
		return false
	}
	return translation == "" || nextAlways
}

// desktopLyricSecondaryAlign 是副行的对齐：交替模式下，下一行预告与主行
// 反向（Cloudy 的 preview 与 alignment=both 规则），形成一左一右的参差；
// 普通对齐时跟随主行。
func desktopLyricSecondaryAlign(main ui.Align, alternate bool) ui.Align {
	if !alternate {
		return main
	}
	if main == ui.Start {
		return ui.End
	}
	return ui.Start
}

// desktopLyricBody 是歌词区：整块可拖动（工具条以下），拖区里不放可点元素。
func (s *Shell) desktopLyricBody(c *ui.Context, look desktopLyricLook, line, next, translation, romanization string, ok bool, lineIdx int, sung, unsung string, hasWords, playing bool) {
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

	top, bottom := float32(10), float32(10)
	if s.desktopLyricToolsUnder {
		bottom = 40
	} else {
		top = 40
	}
	// 胶囊铺满整扇窗，可见边/角就是窗口边/角，缩放的 8px 边、16px 角
	// 命中区才和用户看到的边重合。
	body := ui.Column(c).Grow(1).Fill().Justify(ui.Center).AlignItems(ui.Center)
	if !s.desktopLyricLocked {
		body = body.DragWindow()
	}
	body.Children(func() {
		inner := ui.Column(c).FillWidth().FillHeight().Justify(ui.Center).
			AlignItems(ui.Center).Gap(3).Padding(top, 28, bottom, 28)
		if look.pill.A > 0 {
			inner = inner.Radius(26).Background(look.pill)
		}
		inner.Children(func() {
			switch {
			case !s.hasPlaying:
				ui.Text(c, "未在播放").FontSize(20).FontWeight(500).TextColor(look.unsung)
			case !ok:
				ui.Text(c, "还没有歌词").FontSize(20).FontWeight(500).TextColor(look.unsung)
			default:
				align := desktopLyricAlignFor(s.desktopLyricAlign, lineIdx)
				weight := 400
				if s.desktopLyricBold {
					weight = 700
				}
				edgeWidth := max(float32(1), size*0.045)
				winW, _ := c.Size()
				areaW := winW - 36
				if look.pill.A > 0 {
					areaW -= 56
				}
				k := desktopLyricAltProgress(c.Now(), s.desktopLyricAltAt)
				animateAlt := s.desktopLyricAlign == 3 && k < 1 && !s.desktopLyricAltAt.IsZero()
				fromMain := desktopLyricAlignFor(3, s.desktopLyricAltFrom)
				moveMain, moveTranslation, moveNext := float32(0), float32(0), float32(0)
				if animateAlt {
					// 动画各帧复用同一组测量宽度：只有换行/字号/粗体/窗宽变化才重测。
					wMain, wTrans, wNext := s.desktopLyricWidthsFor(c, line, translation, next, size, nextSize, weight, winW)
					moveMain = desktopLyricSlideOffset(fromMain, align, wMain, areaW, k)
					if translation != "" {
						moveTranslation = desktopLyricSlideOffset(fromMain, align, wTrans, areaW, k)
					}
					if desktopLyricShowNext(translation, next, s.desktopLyricNextLine, s.desktopLyricNextAlways) {
						fromSecondary := desktopLyricSecondaryAlign(fromMain, true)
						toSecondary := desktopLyricSecondaryAlign(align, true)
						moveNext = desktopLyricSlideOffset(fromSecondary, toSecondary, wNext, areaW, k)
					}
				}
				if !hasWords {
					// 没有逐字片段（纯 LRC）：整行大字高亮，与旧行为一致。
					txt := ui.Text(c, line).FontSize(size).FontWeight(weight).TextAlign(align).
						MaxLines(2).LineHeight(1.25).FillWidth().TextColor(look.sung)
					if s.desktopLyricBold {
						txt = txt.Bold()
					}
					if look.edge.A > 0 {
						txt = txt.TextStroke(edgeWidth, look.edge)
					}
					txt.Translate(moveMain, 0)
				} else {
					// 有逐字片段：已唱的字实色加粗，未唱的字暗色。
					rt := ui.RichText(c,
						ui.Span{Text: sung, Weight: weight, Color: look.sung},
						ui.Span{Text: unsung, Weight: weight, Color: look.unsung},
					).FontSize(size).TextAlign(align).MaxLines(2).LineHeight(1.25).FillWidth()
					if look.edge.A > 0 {
						rt = rt.TextStroke(edgeWidth, look.edge)
					}
					rt.Translate(moveMain, 0)
				}
				renderSecondary := func(text string, at ui.Align, shift float32) {
					under := ui.Text(c, text).FontSize(nextSize).TextAlign(at).MaxLines(1).
						LineHeight(1.25).FillWidth().TextColor(look.second)
					if look.edge.A > 0 {
						under = under.TextStroke(max(float32(1), nextSize*0.05), look.edge)
					}
					under.Translate(shift, 0)
				}
				if translation != "" {
					renderSecondary(translation, align, moveTranslation)
				}
				if romanization != "" {
					renderSecondary(romanization, align, moveTranslation)
				}
				if desktopLyricShowNext(translation, next, s.desktopLyricNextLine, s.desktopLyricNextAlways) {
					renderSecondary(next, desktopLyricSecondaryAlign(align, s.desktopLyricAlign == 3), moveNext)
				}
			}
		})
	})
}

// desktopLyricToolbar 是悬停工具胶囊：高 30、圆角 999，永远在朝屏幕中间
// 的一侧。工具条只留 上/播/下 + 更多 + 锁 + 关，其余收进更多弹层。
func (s *Shell) desktopLyricToolbar(c *ui.Context, hovered, locked, playing, below bool) {
	t := c.Theme()
	white := ui.RGB(255, 255, 255)

	row := ui.Row(c).Absolute().Left(0).Right(0).Height(46).
		Justify(ui.Center).AlignItems(ui.Center).PassThrough()
	if below {
		row = row.Bottom(2)
	} else {
		row = row.Top(2)
	}
	target := float32(0)
	if hovered && !locked && !s.desktopLyricMore {
		target = 1
	}
	row = row.Opacity(row.AnimateTo("opacity", target, motionAnim(motionHover)))
	row.Children(func() {
		capsule := ui.Row(c).Height(30).Padding(2).Gap(1).Radius(999).AlignItems(ui.Center).
			Background(ui.Hex("#141418").Mix(t.Accent, 0.18).Alpha(0.94)).
			Border(1, white.Alpha(0.14)).Shadow(0, 6, 16, -6, ui.RGBA(0, 0, 0, 0.50))
		capsule.Children(func() {
			s.desktopLyricCapsuleIcon(c, iconPrev, "上一首", false, func() { s.prevSong() })
			s.desktopLyricCapsuleIcon(c, iconPlay, "播放", true, func() { s.togglePlay() })
			s.desktopLyricCapsuleIcon(c, iconNext, "下一首", false, func() { s.nextSong() })
			desktopLyricRule(c)
			s.desktopLyricCapsuleIcon(c, iconMore, "更多调节", s.desktopLyricMore, func() {
				s.desktopLyricMore = !s.desktopLyricMore
				s.refresh()
			})
			desktopLyricRule(c)
			lockBtn := s.desktopLyricCapsuleIcon(c, iconLyricLock, "锁定（鼠标穿透）", false, func() {
				if s.desktopLyricLocked {
					return
				}
				s.desktopLyricLockNotice = c.Now().Add(1600 * time.Millisecond)
				s.setDesktopLyricLocked(true)
			})
			s.desktopLyricLockBounds = lockBtn.Bounds()
			s.desktopLyricCapsuleIcon(c, iconClose, "关闭桌面歌词", false, func() { s.toggleDesktopLyrics() })
		})
	})
}

func desktopLyricRule(c *ui.Context) {
	ui.Box(c).Size(1, 14).Margin(0, 4).Background(ui.RGBA(255, 255, 255, 0.14))
}

// desktopLyricAlignOption 把界面标签绑到持久化取值：历史数据 0=居中、
// 1=左、2=右、3=交替，界面按 左/中/右/交替 自然顺序展示，不能用下标当值。
type desktopLyricAlignOption struct {
	label string
	value int
}

var desktopLyricAlignOptions = []desktopLyricAlignOption{
	{label: "左", value: 1},
	{label: "中", value: 0},
	{label: "右", value: 2},
	{label: "交替", value: 3},
}

func desktopLyricAlignLabel(align int) string {
	switch align {
	case 1:
		return "左"
	case 2:
		return "右"
	case 3:
		return "交替"
	}
	return "中"
}

// desktopLyricCapsuleIcon 是工具胶囊里 26×26、圆角 13 的图标键。
func (s *Shell) desktopLyricCapsuleIcon(c *ui.Context, icon *ui.SVG, label string, active bool, do func()) ui.Element {
	white := ui.RGB(255, 255, 255)
	b := ui.ButtonBase(c).Size(26, 26).Padding(0).Radius(13).Label(label).Tooltip(label)
	ink := white.Alpha(0.80)
	if active {
		b = b.Background(white.Alpha(0.18))
		ink = white
	} else if b.Hovered() {
		b = b.Background(white.Alpha(0.12))
		ink = white
	}
	if do != nil {
		b = b.OnClick(do)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(ink)
	})
	return b
}

// syncDesktopLyricInputRegion 管理锁定后的独立小锁窗。锁定期间这枚 44×44
// 小窗始终存在：它本身不穿透，能收到真实的 enter/leave；窗口内不悬停时
// 不画任何东西（图标透明度 0），鼠标移进去才淡入锁图标、移开淡出，解锁
// 就点它。歌词窗其余部分整窗穿透，只有这一小块始终接收指针。解锁后销毁
// 小窗并恢复整窗命中。
func (s *Shell) syncDesktopLyricInputRegion(now time.Time) {
	if !s.desktopLyricLocked {
		if s.desktopLyricInputSet && s.deps.ClearDesktopLyricLockHotspot != nil {
			s.deps.ClearDesktopLyricLockHotspot()
		}
		s.desktopLyricInputSet = false
		s.desktopLyricInputRect = ui.Rect{}
		return
	}
	b := s.desktopLyricLockBounds
	if b.W <= 0 || b.H <= 0 || s.deps.SetDesktopLyricLockHotspot == nil {
		return
	}
	// 脏检查：小锁矩形与显隐都没变时，不再每帧调 SetAlwaysOnTop/SetPosition/
	// SetSize（三条窗口请求 × 每帧）。但每秒兜底重申一次：小窗可能被后点到的
	// 下层窗口盖住，也可能随歌词窗重建被销毁，间隔重申把它重新置顶/重建。
	if s.desktopLyricInputSet && s.desktopLyricInputRect == b && now.Sub(s.desktopLyricInputAt) < time.Second {
		return
	}
	s.deps.SetDesktopLyricLockHotspot(int(b.X+0.5), int(b.Y+0.5), int(b.W+0.5), int(b.H+0.5))
	s.desktopLyricInputSet = true
	s.desktopLyricInputRect = b
	s.desktopLyricInputAt = now
}

// desktopLyricMorePanel 是「更多」弹层：双栏紧凑布局。样式/配色/对齐一栏，
// 字号/粗体/副行一栏；对齐是独立四段，粗体单独一行。
func (s *Shell) desktopLyricMorePanel(c *ui.Context, look desktopLyricLook) {
	t := c.Theme()
	white := ui.RGB(255, 255, 255)
	w, h := c.Size()
	pw := min(float32(340), w-24)
	ph := min(float32(180), h-12)
	if pw < 220 {
		pw = max(float32(220), w-12)
	}
	if ph < 120 {
		ph = max(float32(120), h-8)
	}
	panel := ui.Column(c).Absolute().Left((w-pw)/2).Top((h-ph)/2).Width(pw).Height(ph).
		Padding(10).Gap(6).Radius(CardRadius).
		Background(ui.Hex("#1b1b20").Mix(t.Accent, 0.10)).
		Border(1, white.Alpha(0.16)).Shadow(0, 12, 30, -10, ui.RGBA(0, 0, 0, 0.55))
	panel.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "桌面歌词").FontSize(13.5).FontWeight(700).TextColor(white).Grow(1)
			s.desktopLyricCapsuleIcon(c, iconClose, "关闭更多", false, func() {
				s.desktopLyricMore = false
				s.refresh()
			})
		})
		ui.Row(c).FillWidth().Grow(1).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
				desktopLyricMoreRow(c, "样式", func() {
					s.desktopLyricMoreChip(c, desktopLyricLookLabel(s.desktopLyricLook), true, look.sung, func() {
						next := (desktopLyricLookIndex(s.desktopLyricLook) + 1) % len(desktopLyricLooks)
						s.setDesktopLyricLook(desktopLyricLooks[next].id)
					})
				})
				desktopLyricMoreRow(c, "配色", func() {
					s.desktopLyricMoreChip(c, lyricSkinLabel(s.lyricSkin), true, look.sung, func() {
						s.desktopLyricCycleSkin()
					})
				})
				desktopLyricMoreRow(c, "对齐", func() {
					s.desktopLyricAlignSegment(c, look.sung)
				})
			})
			ui.Box(c).Width(1).FillHeight().Background(white.Alpha(0.10))
			ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
				desktopLyricMoreRow(c, "字号", func() {
					s.desktopLyricMoreChipTight(c, "A−", false, look.sung, func() { s.desktopLyricAdjustSize(-2) })
					ui.Text(c, strconv.Itoa(s.desktopLyricSize)).FontSize(12).
						TextColor(white.Alpha(0.78)).SingleLine().Width(24).TextAlign(ui.Center)
					s.desktopLyricMoreChipTight(c, "A+", false, look.sung, func() { s.desktopLyricAdjustSize(2) })
				})
				desktopLyricMoreRow(c, "粗体", func() {
					s.desktopLyricMoreChip(c, "加粗", s.desktopLyricBold, look.sung, func() {
						s.setDesktopLyricStyle(s.desktopLyricNextLine, !s.desktopLyricBold, s.desktopLyricAlign)
					})
				})
				desktopLyricMoreRow(c, "副行", func() {
					s.desktopLyricMoreChip(c, "下一行", s.desktopLyricNextLine, look.sung, func() {
						s.setDesktopLyricStyle(!s.desktopLyricNextLine, s.desktopLyricBold, s.desktopLyricAlign)
					})
					s.desktopLyricMoreChip(c, "译+下行", s.desktopLyricNextAlways, look.sung, func() {
						s.setDesktopLyricNextAlways(!s.desktopLyricNextAlways)
					})
				})
			})
		})
	})
}

// desktopLyricMoreRow 是「短标签 + 一组控件」的一行；标签固定宽度让两栏
// 的控件起点对齐。
func desktopLyricMoreRow(c *ui.Context, label string, controls func()) {
	ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).SingleLine().Width(30).
			TextColor(ui.RGBA(255, 255, 255, 0.55))
		controls()
	})
}

// desktopLyricMoreChip 是弹层里的胶囊选项；active 用当前取色提示选中。
func (s *Shell) desktopLyricMoreChip(c *ui.Context, label string, active bool, lamp ui.Color, do func()) {
	white := ui.RGB(255, 255, 255)
	b := ui.ButtonBase(c).Height(26).Padding(0, 10).Radius(999).Label(label).Tooltip(label)
	bg, ink := white.Alpha(0.08), white.Alpha(0.78)
	if active {
		bg, ink = lamp.Alpha(0.28), white
	}
	if b.Hovered() {
		bg, ink = white.Alpha(0.16), white
	}
	b = b.Background(bg).OnClick(do)
	b.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(500).SingleLine().TextColor(ink)
	})
}

// desktopLyricAlignSegment 是四段对齐控件：一条胶囊轨道里放 左/中/右/
// 交替，选中段用当前样式取色填底。
func (s *Shell) desktopLyricAlignSegment(c *ui.Context, lamp ui.Color) {
	white := ui.RGB(255, 255, 255)
	track := ui.Row(c).Height(26).Padding(2).Gap(2).Radius(999).
		Background(white.Alpha(0.08))
	track.Children(func() {
		for _, opt := range desktopLyricAlignOptions {
			opt := opt
			active := s.desktopLyricAlign == opt.value
			chip := ui.ButtonBase(c).Height(22).Padding(0, 7).Radius(999).Label(opt.label).Tooltip("对齐·" + opt.label)
			bg, ink := ui.Transparent, white.Alpha(0.72)
			if active {
				bg, ink = lamp.Alpha(0.30), white
			} else if chip.Hovered() {
				bg, ink = white.Alpha(0.12), white
			}
			chip = chip.Background(bg).OnClick(func() {
				s.setDesktopLyricStyle(s.desktopLyricNextLine, s.desktopLyricBold, opt.value)
			})
			chip.Children(func() {
				ui.Text(c, opt.label).FontSize(11).FontWeight(500).SingleLine().TextColor(ink)
			})
		}
	})
}

// desktopLyricMoreChipTight 是更窄的胶囊，给对齐四段与字号放入半栏。
func (s *Shell) desktopLyricMoreChipTight(c *ui.Context, label string, active bool, lamp ui.Color, do func()) {
	white := ui.RGB(255, 255, 255)
	b := ui.ButtonBase(c).Height(24).Padding(0, 7).Radius(999).Label(label).Tooltip(label)
	bg, ink := white.Alpha(0.08), white.Alpha(0.78)
	if active {
		bg, ink = lamp.Alpha(0.28), white
	}
	if b.Hovered() {
		bg, ink = white.Alpha(0.16), white
	}
	b = b.Background(bg).OnClick(do)
	b.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).SingleLine().TextColor(ink)
	})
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
						ui.Text(c, "已锁定 · 移到歌词上点小锁解锁").FontSize(12.5).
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

// DesktopLyricLockHotspot 是锁定后的 44×44 独立小窗内容。这扇窗始终存在
// 且不穿透鼠标，能收到真实的 enter/leave；不悬停时不画任何东西，鼠标移进
// 去才淡入解锁图标、移开淡出，点它解锁。歌词窗其余部分整窗穿透，只有这
// 44×44 一块始终接收指针。
func DesktopLyricLockHotspot(s *Shell) func(c *ui.Context) { return s.desktopLyricLockHotspotView }

func (s *Shell) desktopLyricLockHotspotView(c *ui.Context) {
	defer s.updateGate.frame()()
	white := ui.RGB(255, 255, 255)
	// 整窗完全透明：只画那枚描边锁形图标，不要任何圆形底/阴影/发光。
	c.Root().Background(ui.Transparent)
	hit := ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).
		Label("解锁桌面歌词").
		OnClick(func() { s.setDesktopLyricLocked(false) })
	// 不靠全局指针（Wayland 给的位置不可靠）：小窗本身接收真实指针事件，
	// 由它的 Hovered() 驱动显隐。截图/无指针的离屏环境用 ECHO_LYRIC_HOTSPOT_FORCE
	// 强制显示。
	target := float32(0)
	if hit.Hovered() || os.Getenv("ECHO_LYRIC_HOTSPOT_FORCE") != "" {
		target = 1
	}
	// 140ms 透明度过渡：出现淡入、移开淡出。NonMotion 让系统减少动态时仍淡入。
	op := hit.AnimateTo("hotspot-op", target,
		ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true})
	hit.Children(func() {
		ui.Icon(c, iconLyricUnlock).Size(18, 18).TextColor(white).Opacity(op)
	})
}

// setDesktopLyricStyle 应用并保存下一行预览/加粗/对齐。
func (s *Shell) setDesktopLyricStyle(nextLine, bold bool, align int) {
	if align < 0 || align > 3 {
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

// setDesktopLyricLook 应用并保存桌面歌词背景样式。
func (s *Shell) setDesktopLyricLook(look string) {
	s.desktopLyricLook = normalizeDesktopLyricLook(look)
	if save := s.deps.SaveDesktopLyricLook; save != nil {
		if err := save(s.desktopLyricLook, s.desktopLyricNextAlways); err != nil {
			log.Printf("ui: 保存桌面歌词样式失败: %v", err)
		}
	}
	s.refresh()
}

// setDesktopLyricNextAlways 应用并保存「有翻译时也显示下一行」。
func (s *Shell) setDesktopLyricNextAlways(on bool) {
	s.desktopLyricNextAlways = on
	if save := s.deps.SaveDesktopLyricLook; save != nil {
		if err := save(s.desktopLyricLook, on); err != nil {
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
			s.notice = "保存桌面歌词锁定失败：" + s.briefReason(err)
		}
	}
	if on {
		// 锁定瞬间立刻放小锁，避免下一帧才出现；之后交给
		// syncDesktopLyricInputRegion 每帧重申位置与置顶。
		if b := s.desktopLyricLockBounds; b.W > 0 && b.H > 0 && s.deps.SetDesktopLyricLockHotspot != nil {
			s.deps.SetDesktopLyricLockHotspot(int(b.X+0.5), int(b.Y+0.5), int(b.W+0.5), int(b.H+0.5))
			s.desktopLyricInputSet = true
			s.desktopLyricInputRect = b
		}
	} else if s.desktopLyricInputSet && s.deps.ClearDesktopLyricLockHotspot != nil {
		s.deps.ClearDesktopLyricLockHotspot()
		s.desktopLyricInputSet = false
		s.desktopLyricInputRect = ui.Rect{}
	}
	s.refresh()
}

// SetDesktopLyricLockedState 由 main 在托盘/快捷键/重建窗口后同步界面状态，
// 只改界面副本，不再回调 deps（避免重复落盘）。
func (s *Shell) SetDesktopLyricLockedState(on bool) {
	s.desktopLyricLocked = on
	if !on && s.desktopLyricInputSet && s.deps.ClearDesktopLyricLockHotspot != nil {
		s.deps.ClearDesktopLyricLockHotspot()
		s.desktopLyricInputSet = false
		s.desktopLyricInputRect = ui.Rect{}
	}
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
	iconLyricLock = iconSVG(`<rect x="5" y="10" width="14" height="10" rx="2"/>` +
		`<path d="M8 10V7a4 4 0 0 1 8 0v3"/>`)
	iconLyricUnlock = iconSVG(`<rect x="5" y="10" width="14" height="10" rx="2"/>` +
		`<path d="M8 10V7a4 4 0 0 1 7.5-1.5"/>`)
)

const (
	desktopLyricDefaultWidth  = 900
	desktopLyricDefaultHeight = 160
)
