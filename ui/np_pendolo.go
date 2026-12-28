package ui

// 时计播放页皮肤：Folia pendolo（AGPL-3.0）的二维高配简化版。
//
// 左半是钟表机芯：主齿轮、中心轮、摆轮/游丝、传动轮、秒轮与（大窗时）
// 行星轮；播放时齿轮缓慢转动，换句时整条歌词轨道像擒纵机构一样转过一格。
// 歌词沿表盘右侧弧线分布，当前句在焦点轴（0°）并高亮，其余句按距离变淡；
// 点击歌词可跳转。所有几何路径与文本测量都缓存，每帧只更新角度与高亮。
//
// 高负载样式：设置里标注「高负载」；小窗或系统「减弱动效」时自动减少齿轮
// 细节并降低刷新率。全部颜色取自页面 token（accent / white），不引入图片、
// 新依赖、cgo 或 webview。

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// pendoloMeasureKey 是文本测量缓存键。
type pendoloMeasureKey struct {
	text   string
	size   float32
	weight int
	width  float32
}

// pendoloMeasured 是缓存下来的文本尺寸。
type pendoloMeasured struct {
	w, h float32
}

// pendoloGear 保存一只齿轮的缓存路径（坐标已按当前布局生成）。
type pendoloGear struct {
	outline *ui.Path
	spokes  *ui.Path
}

// pendoloGeomKey 是齿轮几何缓存的失效键。
type pendoloGeomKey struct {
	cx, cy, dialR float32
	detail        int
}

// pendoloGeometry 是一整套缓存好的齿轮路径。
type pendoloGeometry struct {
	key        pendoloGeomKey
	main       pendoloGear
	hub        pendoloGear
	balance    pendoloGear
	trans      pendoloGear
	second     pendoloGear
	idler      pendoloGear
	planets    [3]pendoloGear
	hairspring *ui.Path
	arrow      *ui.Path
}

// pendoloState 是时计皮肤跨帧保持的状态（挂在 Shell 上）。
type pendoloState struct {
	phase  float64 // 机芯相位（秒）
	anchor float32 // 连续歌词锚点，向当前句弹簧靠拢
	// anchorInit 保证首次进入时直接就位，不从第 0 句滚过来。
	anchorInit bool
	lastFrame  time.Time
	lastActive int
	kickAt     time.Time
	songID     string
	doc        *LyricDoc
	specs      []pendoloLineSpec
	geom       *pendoloGeometry
	measure    map[pendoloMeasureKey]pendoloMeasured
	measureW   float32
	font       string
	hover      int
	// 布局/弧线/文本 span 的复用缓存，避免每帧重新分配。
	layoutKey  pendoloLayoutKey
	layout     pendoloDialLayout
	layoutSet  bool
	arcScratch pendoloArcScratch
	spans      []ui.Span
}

// pendoloLayoutKey 是窗口 morph 时的布局缓存键：按 8 DIP 分桶，避免每帧
// 改一点尺寸就重建整套齿轮 Path。
type pendoloLayoutKey struct {
	w, h   int
	detail int
}

// pendoloPalette 是时计皮肤的颜色 token（全部由页面 accent / white 派生）。
type pendoloPalette struct {
	ink    ui.Color
	faint  ui.Color
	accent ui.Color
	strong ui.Color
	fill   ui.Color
	hair   ui.Color
	glow   ui.Color
}

func pendoloPaletteFor(accent, white ui.Color) pendoloPalette {
	return pendoloPalette{
		ink:    white,
		faint:  white.Alpha(0.16),
		accent: accent.Alpha(0.78),
		strong: accent.Alpha(0.95),
		fill:   accent.Alpha(0.07),
		hair:   white.Alpha(0.28),
		glow:   accent.Alpha(0.20),
	}
}

// npPendoloPane 画时计皮肤。
func (s *Shell) npPendoloPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	hbody := max(float32(120), h-96)
	contentH := max(float32(100), hbody-64)
	reduced := c.Preferences().ReduceMotion || s.motionLevel == motionOff
	detail := pendoloDetailFor(w, contentH, reduced)
	st := &s.npPendolo
	layout := s.npPendoloCachedLayout(w, contentH, detail)

	// 歌词文档变化时重建纯文本 spec，之后每帧只做缓存查询。
	lines := []LyricLine(nil)
	if s.lyricDoc != nil {
		lines = s.lyricDoc.Lines
	}
	if st.doc != s.lyricDoc {
		st.doc = s.lyricDoc
		st.specs = make([]pendoloLineSpec, len(lines))
		for i, line := range lines {
			st.specs[i] = pendoloLineSpec{
				Text:         line.Text,
				Translation:  line.Translation,
				Romanization: line.Romanization,
			}
		}
	}
	if st.songID != s.nowPlaying.ID {
		st.songID = s.nowPlaying.ID
		st.anchorInit = false
		st.lastActive = -999
		st.kickAt = time.Time{}
	}
	if st.measure == nil || st.measureW != layout.TextW || st.font != s.fontFamily {
		st.measure = make(map[pendoloMeasureKey]pendoloMeasured)
		st.measureW = layout.TextW
		st.font = s.fontFamily
	}
	measure := s.npPendoloMeasurer(c)

	now := c.Now()
	var dt float64
	if !st.lastFrame.IsZero() {
		dt = now.Sub(st.lastFrame).Seconds()
		if dt < 0 || dt > 0.25 {
			dt = 0
		}
	}
	st.lastFrame = now
	playing := s.npPlaying()
	if playing && dt > 0 && !reduced {
		st.phase += dt
	}
	active := -1
	if len(lines) > 0 {
		active = s.lyricIndexAt(pos)
		if active < 0 {
			active = 0
		}
	}
	target := float32(active)
	if active < 0 {
		target = 0
	}
	if !st.anchorInit {
		st.anchor, st.anchorInit = target, true
		st.lastActive = active
	}
	if reduced {
		st.anchor = target
	} else if dt > 0 {
		k := float32(min(1, dt*8))
		st.anchor += (target - st.anchor) * k
		if npAbs32(st.anchor-target) < 0.002 {
			st.anchor = target
		}
	}
	if active != st.lastActive {
		if st.lastActive != -999 {
			st.kickAt = now
		}
		st.lastActive = active
	}
	kick := float32(0)
	if !st.kickAt.IsZero() {
		age := now.Sub(st.kickAt).Seconds()
		if age >= 0 && age < 0.7 {
			kick = float32(math.Exp(-age * 6))
		} else {
			st.kickAt = time.Time{}
		}
	}

	slots := pendoloArcSlotsInto(&st.arcScratch, st.specs, active, st.anchor, layout, measure)

	area := ui.Box(c.Key("pendolo-skin")).Fill().Clip()
	area.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			// MyGo 只有在 down 阶段接管后才会继续投递 up；这里必须吞下
			// 歌词上的主键按下，否则 Clicked/Up 永远不会到达。
			return ev.Button == 0 && pendoloHitTest(slots, ev.X, ev.Y) >= 0
		case ui.InputPointerMove:
			hit := pendoloHitTest(slots, ev.X, ev.Y)
			if hit != st.hover {
				st.hover = hit
				c.After(16 * time.Millisecond)
			}
			return hit >= 0
		case ui.InputPointerUp:
			if ev.Button != 0 {
				return false
			}
			if hit := pendoloHitTest(slots, ev.X, ev.Y); hit >= 0 {
				s.npPendoloSeek(hit)
				return true
			}
		}
		return false
	})
	area.Children(func() {
		ui.Box(c).Fill().PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			// Painter 用窗口坐标；布局/槽位是面板内坐标，整体平移一次。
			p.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
				s.npPendoloDraw(p, layout, st, kick, pos, accent, white, slots)
			})
		})
		s.npPendoloHeader(c, white)
		s.npPendoloFooter(c, pos, accent, white)
	})

	settling := npAbs32(st.anchor-target) > 0.002
	if playing || settling {
		c.After(pendoloFrameInterval(detail, reduced))
	}
}

// npPendoloCachedLayout 按 8 DIP 分桶缓存表盘布局；窗口 morph 期间尺寸连续
// 变化时不会每帧重建齿轮 Path 与文本测量。
func (s *Shell) npPendoloCachedLayout(w, h float32, detail int) pendoloDialLayout {
	st := &s.npPendolo
	key := pendoloLayoutKey{
		w:      int(math.Round(float64(w) / 8)),
		h:      int(math.Round(float64(h) / 8)),
		detail: detail,
	}
	if !st.layoutSet || st.layoutKey != key {
		st.layout = pendoloLayoutFor(w, h, detail)
		st.layoutKey = key
		st.layoutSet = true
	}
	return st.layout
}

// npPendoloSeek 跳到第 i 句歌词。
func (s *Shell) npPendoloSeek(i int) {
	if s.player == nil || s.lyricDoc == nil || i < 0 || i >= len(s.lyricDoc.Lines) {
		return
	}
	s.player.Seek(s.lyricDoc.Lines[i].At)
	s.refresh()
}

// npPendoloMeasurer 返回带缓存的测量函数；每帧只查表。
func (s *Shell) npPendoloMeasurer(c *ui.Context) pendoloTextMeasurer {
	st := &s.npPendolo
	return func(text string, size float32, weight int, maxWidth float32) (float32, float32) {
		if text == "" {
			return 0, 0
		}
		key := pendoloMeasureKey{text: text, size: size, weight: weight, width: maxWidth}
		if m, ok := st.measure[key]; ok {
			return m.w, m.h
		}
		w, h := c.MeasureText(maxWidth, ui.Span{Text: text, Size: size, Weight: weight, Font: s.fontFamily})
		if len(st.measure) > 4096 {
			st.measure = make(map[pendoloMeasureKey]pendoloMeasured)
		}
		st.measure[key] = pendoloMeasured{w: w, h: h}
		return w, h
	}
}

// npPendoloHeader 是左上角歌名与皮肤标识。
func (s *Shell) npPendoloHeader(c *ui.Context, white ui.Color) {
	song := s.nowPlaying
	ui.Column(c).Absolute().Left(28).Top(16).Gap(2).PassThrough().Children(func() {
		ui.Text(c, s.tr("时计")+" · "+s.tr("钟表机械")).FontSize(11.5).FontWeight(600).TextColor(white.Alpha(0.42))
		ui.Text(c, songTitle(song)).FontSize(16).FontWeight(700).TextColor(white.Alpha(0.92)).SingleLine().MaxWidth(360)
		if artists := joinArtists(song.Artists); artists != "" {
			ui.Text(c, artists).FontSize(12).TextColor(white.Alpha(0.52)).SingleLine().MaxWidth(360)
		}
	})
}

// npPendoloFooter 是底部进度与播放控件。
func (s *Shell) npPendoloFooter(c *ui.Context, pos time.Duration, accent, white ui.Color) {
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 84, 10, 84).Gap(4).
		PassThrough().Children(func() {
		s.npScrub(c, pos, accent, white)
		s.npTransport(c, white)
	})
}

// npPendoloDraw 画一帧表盘、齿轮与弧线歌词。
func (s *Shell) npPendoloDraw(p *ui.Painter, l pendoloDialLayout, st *pendoloState, kick float32,
	pos time.Duration, accent, white ui.Color, slots []pendoloSlot) {
	if l.DialR <= 0 {
		return
	}
	pal := pendoloPaletteFor(accent, white)

	// 表盘下的暗色渐隐与强调色呼吸；不遮住整页背景。
	haloR := l.DialR * 1.65
	p.FillRadialGradient(ui.Rect{X: l.CX - haloR, Y: l.CY - haloR, W: haloR * 2, H: haloR * 2},
		ui.RadialGradient{
			Stops: []ui.GradientStop{
				{Color: s.pal.cardShade.Alpha(0.55), At: 0},
				{Color: s.pal.cardShade.Alpha(0.18), At: 0.62},
				{Color: s.pal.cardShade.Alpha(0), At: 1},
			},
			Radius: haloR,
		}, 0)
	p.FillRadialGradient(ui.Rect{X: l.CX - haloR, Y: l.CY - haloR, W: haloR * 2, H: haloR * 2},
		ui.RadialGradient{
			Stops: []ui.GradientStop{
				{Color: pal.glow.Alpha(0.12), At: 0},
				{Color: pal.glow.Alpha(0), At: 1},
			},
			Radius: haloR,
		}, 0)

	// 同心导环。
	rings := []float32{0.30, 0.60, 0.85, 1.15, 1.40}
	if l.Detail == 1 {
		rings = []float32{0.60, 0.85, 1.15, 1.40}
	} else if l.Detail == 0 {
		rings = []float32{0.85, 1.15}
	}
	for _, f := range rings {
		r := l.DialR * f
		p.Stroke(ui.Rect{X: l.CX - r, Y: l.CY - r, W: r * 2, H: r * 2}, pal.faint.Alpha(0.55), r, 1)
	}

	// 外圈刻度；随相位缓慢转动。
	tickCount := 60
	if l.Detail == 1 {
		tickCount = 24
	} else if l.Detail == 0 {
		tickCount = 12
	}
	outer := l.DialR * 1.15
	tickShift := float32(st.phase) * 0.03
	for i := 0; i < tickCount; i++ {
		a := float32(i)*2*math.Pi/float32(tickCount) + tickShift
		major := l.Detail == 2 && i%5 == 0
		if l.Detail == 1 {
			major = i%3 == 0
		}
		ln := float32(5)
		col := pal.faint.Alpha(0.7)
		if major {
			ln = 10
			col = pal.accent.Alpha(0.38)
		}
		p.Line(l.CX+outer*float32(math.Cos(float64(a))), l.CY+outer*float32(math.Sin(float64(a))),
			l.CX+(outer+ln)*float32(math.Cos(float64(a))), l.CY+(outer+ln)*float32(math.Sin(float64(a))), 1, col)
	}

	// 主齿轮与内部辐轮。所有旋转角以度为单位，来自 pendoloGearAnglesFor。
	geo := s.npPendoloGeometry(l)
	angles := pendoloGearAnglesFor(st.phase, st.anchor)
	pendoloDrawGear(p, geo.main, l.CX, l.CY, angles.Main, pal.hair, pal.fill, 1.8, 1.3)
	// 主轮下方的斜纹（仅完整档）。
	if l.Detail == 2 {
		p.Transform(ui.Rotation(angles.Main), l.CX, l.CY, func() {
			inner := l.DialR * 0.62
			outerR := l.DialR * 0.82
			for i := 0; i < 48; i++ {
				a := float32(i) * 2 * math.Pi / 48
				c, sn := float32(math.Cos(float64(a))), float32(math.Sin(float64(a)))
				r0 := inner
				if i%2 == 1 {
					r0 = inner + (outerR-inner)*0.3
				}
				p.Line(l.CX+r0*c, l.CY+r0*sn, l.CX+outerR*c, l.CY+outerR*sn, 0.7, pal.faint.Alpha(0.75))
			}
		})
	}
	// 中心轮反向转。
	pendoloDrawGear(p, geo.hub, l.CX, l.CY, -angles.Main*2.4, pal.accent, ui.Color{}, 2, 0)
	p.Fill(ui.Rect{X: l.CX - 3, Y: l.CY - 3, W: 6, H: 6}, pal.strong, 3)

	// 摆轮、游丝与宝石轴承。
	bx, by := l.CX+l.DialR*0.24, l.CY-l.DialR*0.68
	pendoloDrawGear(p, geo.balance, bx, by, angles.Balance, pal.accent, pal.fill.Alpha(0.8), 1.7, 0)
	p.Transform(ui.Rotation(angles.Balance*1.4), bx, by, func() {
		p.StrokePath(geo.hairspring, 0.9, pal.accent.Alpha(0.32))
	})
	p.Stroke(ui.Rect{X: bx - l.DialR*0.12, Y: by - l.DialR*0.12, W: l.DialR * 0.24, H: l.DialR * 0.24},
		pal.faint.Alpha(0.8), l.DialR*0.12, 1)

	// 传动轮与秒轮（秒轮按播放秒数一齿一齿走）。
	tx, ty := l.CX+l.DialR*0.30, l.CY+l.DialR*0.78
	pendoloDrawGear(p, geo.trans, tx, ty, angles.Trans, pal.hair.Alpha(0.9), ui.Color{}, 1.6, 1.1)
	sx, sy := l.CX+l.DialR*0.68, l.CY+l.DialR*0.76
	pendoloDrawGear(p, geo.second, sx, sy, angles.Second, pal.accent, pal.fill.Alpha(0.7), 1.6, 1.1)
	if l.Detail == 2 {
		ix, iy := (tx+sx)/2+l.DialR*0.04, (ty+sy)/2-l.DialR*0.02
		pendoloDrawGear(p, geo.idler, ix, iy, -angles.Main*2.2, pal.faint.Alpha(0.9), ui.Color{}, 1.2, 0)
		// 行星轮整组绕轮心公转，各自再绕自己的轴自转。
		p.Transform(ui.Rotation(angles.Orbit), l.CX, l.CY, func() {
			for i := range geo.planets {
				a := float64(i) * 2 * math.Pi / 3
				px := l.CX + l.DialR*0.52*float32(math.Cos(a))
				py := l.CY + l.DialR*0.52*float32(math.Sin(a))
				pendoloDrawGear(p, geo.planets[i], px, py, angles.Planet+float32(i)*30, pal.faint.Alpha(0.8), ui.Color{}, 1.3, 0)
			}
		})
	}

	// 焦点轴与箭头：指向歌词环的 0°。
	axisEnd := l.RingR - 8
	p.Line(l.CX+l.DialR*0.8, l.CY, l.CX+axisEnd, l.CY, 2, pal.accent)
	p.FillPath(geo.arrow, pal.strong)
	dotR := 2.5 + kick*2.5
	p.Fill(ui.Rect{X: l.CX + l.RingR - dotR, Y: l.CY - dotR, W: dotR * 2, H: dotR * 2}, pal.strong, dotR)

	// 歌词。
	if len(slots) == 0 {
		msg := "♪ " + s.tr("暂无歌词")
		switch s.lyricsState {
		case stateLoading:
			msg = "♪ " + s.tr("歌词加载中…")
		case stateError, stateUnavailable:
			msg = "♪ " + s.tr("歌词加载失败")
		}
		p.RichText(l.CX+l.RingR+18, l.CY-12, max(120, l.TextW),
			ui.Span{Text: msg, Size: 16 * l.FontScale, Weight: 600, Color: white.Alpha(0.45), Font: s.fontFamily})
		return
	}
	s.npPendoloDrawLyrics(p, slots, pos, pal)
}

// npPendoloDrawLyrics 画弧线歌词；当前句按逐字进度着色并带柔光。
// span 切片复用 state 缓存；每句按测量块高夹裁，长句/长译文不会溢出到下一句。
func (s *Shell) npPendoloDrawLyrics(p *ui.Painter, slots []pendoloSlot, pos time.Duration, pal pendoloPalette) {
	lines := s.lyricDoc.Lines
	st := &s.npPendolo
	spans := st.spans[:0]
	for _, slot := range slots {
		if slot.Index < 0 || slot.Index >= len(lines) {
			continue
		}
		line := lines[slot.Index]
		alpha := slot.Alpha
		if slot.Index == st.hover {
			alpha = min(1, alpha+0.20)
		}
		p.Transform(ui.Rotation(slot.AngleDeg*0.28), slot.X, slot.Y, func() {
			rect := ui.Rect{X: slot.TextX - 10, Y: slot.TextY - 8, W: slot.Width + 20, H: slot.Height + 16}
			if slot.Active {
				p.FillRadialGradient(rect, ui.RadialGradient{
					Stops: []ui.GradientStop{
						{Color: pal.glow.Alpha(0.18), At: 0},
						{Color: pal.glow.Alpha(0), At: 1},
					},
					Radius: max(60, slot.Width*0.6),
				}, 12)
			}
			clip := ui.Rect{X: slot.TextX - 2, Y: slot.TextY - 2, W: slot.Width + 4, H: slot.Height + 4}
			p.Clip(clip, 0, func() {
				if slot.Active {
					// 当前句保持白字可读；有逐字数据时已唱部分混入强调色。纯 LRC
					// 没有逐字进度，不能把整句染成可能很暗的 accent。
					sung, unsung := lyricLineSpans(line, pos)
					if len(line.Words) == 0 {
						sung, unsung = "", line.Text
					}
					sungColor := pal.ink.Mix(pal.strong, 0.35)
					spans = spans[:0]
					if sung != "" {
						spans = append(spans, ui.Span{Text: sung, Size: slot.Block.MainSize, Weight: 800, Color: sungColor, Font: s.fontFamily})
					}
					if unsung != "" {
						spans = append(spans, ui.Span{Text: unsung, Size: slot.Block.MainSize, Weight: 800, Color: pal.ink, Font: s.fontFamily})
					}
					if len(spans) == 0 {
						spans = append(spans, ui.Span{Text: line.Text, Size: slot.Block.MainSize, Weight: 800, Color: pal.ink, Font: s.fontFamily})
					}
					p.RichText(slot.TextX, slot.TextY, slot.Width, spans...)
				} else {
					spans = spans[:0]
					spans = append(spans, ui.Span{Text: line.Text, Size: slot.Block.MainSize, Weight: 700, Color: pal.ink.Alpha(alpha * 0.78), Font: s.fontFamily})
					p.RichText(slot.TextX, slot.TextY, slot.Width, spans...)
				}
				y := slot.TextY + slot.Block.MainH
				if line.Romanization != "" {
					y += slot.Block.Gap
					spans = spans[:0]
					spans = append(spans, ui.Span{Text: line.Romanization, Size: slot.Block.RomSize, Weight: 500, Color: pal.ink.Alpha(alpha * 0.52), Font: s.fontFamily})
					p.RichText(slot.TextX, y, slot.Width, spans...)
					y += slot.Block.RomH
				}
				if line.Translation != "" {
					y += slot.Block.Gap
					subAlpha := alpha * 0.55
					if slot.Active {
						subAlpha = 0.72
					}
					spans = spans[:0]
					spans = append(spans, ui.Span{Text: line.Translation, Size: slot.Block.SubSize, Weight: 500, Color: pal.ink.Alpha(subAlpha), Font: s.fontFamily})
					p.RichText(slot.TextX, y, slot.Width, spans...)
				}
			})
		})
	}
	st.spans = spans
}

// npPendoloGeometry 取或重建当前布局的齿轮路径缓存。
func (s *Shell) npPendoloGeometry(l pendoloDialLayout) *pendoloGeometry {
	st := &s.npPendolo
	key := pendoloGeomKey{cx: l.CX, cy: l.CY, dialR: l.DialR, detail: l.Detail}
	if st.geom != nil && st.geom.key == key {
		return st.geom
	}
	geo := &pendoloGeometry{key: key}
	geo.main = pendoloBuildGear(l.CX, l.CY, l.DialR+6, 36, 9, 6, 0.20, 0.85)
	geo.arrow = pendoloBuildArrow(l)
	geo.hub = pendoloBuildGear(l.CX, l.CY, l.DialR*0.22, 12, 5, 0, 0, 0)
	bx, by := l.CX+l.DialR*0.24, l.CY-l.DialR*0.68
	geo.balance = pendoloBuildGear(bx, by, l.DialR*0.24, 20, 6, 0, 0, 0)
	geo.hairspring = pendoloBuildHairspring(bx, by, l.DialR*0.24*0.56, l.DialR*0.24*0.88, 3.2)
	tx, ty := l.CX+l.DialR*0.30, l.CY+l.DialR*0.78
	geo.trans = pendoloBuildGear(tx, ty, l.DialR*0.34, 24, 6, 5, 0.25, 0.85)
	sx, sy := l.CX+l.DialR*0.68, l.CY+l.DialR*0.76
	geo.second = pendoloBuildGear(sx, sy, l.DialR*0.16, 15, 4, 4, 0.28, 0.76)
	if l.Detail == 2 {
		ix, iy := (tx+sx)/2+l.DialR*0.04, (ty+sy)/2-l.DialR*0.02
		geo.idler = pendoloBuildGear(ix, iy, l.DialR*0.08, 10, 3, 0, 0, 0)
		for i := range geo.planets {
			a := float64(i) * 2 * math.Pi / 3
			px := l.CX + l.DialR*0.52*float32(math.Cos(a))
			py := l.CY + l.DialR*0.52*float32(math.Sin(a))
			geo.planets[i] = pendoloBuildGear(px, py, l.DialR*0.16, 14, 4, 0, 0, 0)
		}
	}
	st.geom = geo
	return geo
}

// pendoloBuildGear 生成一只齿轮的外轮廓与内部辐轮路径（绝对坐标，缓存后旋转）。
func pendoloBuildGear(cx, cy, radius float32, teeth int, depth float32, spokes int, hubRatio, rimRatio float32) pendoloGear {
	var g pendoloGear
	if teeth < 3 {
		teeth = 3
	}
	path := &ui.Path{}
	innerR := radius - depth
	step := 2 * math.Pi / float32(teeth)
	for i := 0; i < teeth; i++ {
		base := float32(i) * step
		a0 := base - step*0.23
		a1 := base - step*0.12
		a2 := base + step*0.12
		a3 := base + step*0.23
		x0, y0 := cx+innerR*float32(math.Cos(float64(a0))), cy+innerR*float32(math.Sin(float64(a0)))
		x1, y1 := cx+radius*float32(math.Cos(float64(a1))), cy+radius*float32(math.Sin(float64(a1)))
		x2, y2 := cx+radius*float32(math.Cos(float64(a2))), cy+radius*float32(math.Sin(float64(a2)))
		x3, y3 := cx+innerR*float32(math.Cos(float64(a3))), cy+innerR*float32(math.Sin(float64(a3)))
		if i == 0 {
			path.MoveTo(x0, y0)
		} else {
			path.LineTo(x0, y0)
		}
		path.LineTo(x1, y1).LineTo(x2, y2).LineTo(x3, y3)
	}
	path.Close()
	g.outline = path
	if spokes > 0 {
		sp := &ui.Path{}
		hubR, rimR := radius*hubRatio, radius*rimRatio
		sp.Circle(cx, cy, hubR)
		sp.Circle(cx, cy, rimR)
		midR := (hubR + rimR) * 0.5
		holeR := (rimR - hubR) * 0.22
		for i := 0; i < spokes; i++ {
			a := float32(i) * 2 * math.Pi / float32(spokes)
			c, s := float32(math.Cos(float64(a))), float32(math.Sin(float64(a)))
			sp.MoveTo(cx+hubR*c, cy+hubR*s).LineTo(cx+rimR*c, cy+rimR*s)
			ha := a + math.Pi/float32(spokes)
			sp.Circle(cx+midR*float32(math.Cos(float64(ha))), cy+midR*float32(math.Sin(float64(ha))), holeR)
		}
		g.spokes = sp
	}
	return g
}

// pendoloBuildArrow 生成焦点轴箭头路径（缓存，不在每帧 new Path）。
func pendoloBuildArrow(l pendoloDialLayout) *ui.Path {
	ax := l.CX + l.RingR - 8
	path := &ui.Path{}
	path.MoveTo(ax-8, l.CY-4)
	path.LineTo(ax+1, l.CY)
	path.LineTo(ax-8, l.CY+4)
	path.Close()
	return path
}

// pendoloBuildHairspring 生成摆轮游丝（螺旋线）路径。
func pendoloBuildHairspring(cx, cy, startR, endR float32, coils float32) *ui.Path {
	path := &ui.Path{}
	steps := int(coils * 64)
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		angle := t * coils * 2 * math.Pi
		r := startR + (endR-startR)*float32(math.Pow(float64(t), 0.9))
		x := cx + r*float32(math.Cos(float64(angle)))
		y := cy + r*float32(math.Sin(float64(angle)))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path
}

// pendoloDrawGear 用缓存路径画一只齿轮；angleDeg 是度数，fill 为零色时只描边。
func pendoloDrawGear(p *ui.Painter, g pendoloGear, cx, cy, angleDeg float32, stroke, fill ui.Color, width, spokeWidth float32) {
	if g.outline == nil {
		return
	}
	p.Transform(ui.Rotation(angleDeg), cx, cy, func() {
		if fill.A != 0 {
			p.FillPath(g.outline, fill)
		}
		p.StrokePath(g.outline, width, stroke)
		if g.spokes != nil && spokeWidth > 0 {
			p.StrokePath(g.spokes, spokeWidth, stroke.Alpha(0.7))
		}
	})
}
