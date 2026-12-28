package ui

// 「米偌」播放页皮肤：半透明纸面卡片 + 缓慢流动的细线 + 逐字错落地“写出”
// 歌词。视觉参考 Folia 0.8.6 的 miro visualizer（AGPL-3.0）的纸面/逐字书写
// 语义，但按 Cloudy 设计系统重做：纸面、字色、强调色、圆角全部来自当前主题
// token，不搬 React/CSS，也不用外部手写字体——用字体错落、轻微旋转和下划线
// 模拟手写。
//
// 歌词数据沿用 shell 的 lyricDoc / lyricIndexAt / player.Position 接口，不另建
// 解析。文字排版缓存在 miroState 里，滚动细线复用 Path 的底层数组，正常播放
// 时每帧不重新分配大对象。

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// miroLayoutKey 是排版缓存的输入；字段都可比较，逐帧比较不分配字符串。
type miroLayoutKey struct {
	song, text, translation, romanization, font string
	index, words                                int
	at, next                                    time.Duration
	wordHash                                    uint64
	w, h, contentH, fontSize                    float32
}

// miroState 是米偌皮肤的排版缓存与画笔缓存（每 Shell 一份）。
type miroState struct {
	layoutKey    miroLayoutKey
	layout       miroLineLayout
	times        []miroGlyphTime
	page         miroPageWindow
	lineAt       time.Duration
	translation  string
	romanization string
	transSize    float32
	transH       float32
	transW       float32
	romSize      float32
	romH         float32
	romW         float32
	wrapW        float32
	blockH       float32
	wave         ui.Path
	grain        ui.Path
	grainRect    ui.Rect
	waveBase     time.Time
	underline    ui.Path
}

// miroPalette 是纸面用色，全部从 Cloudy theme 派生。
type miroPalette struct {
	paper, edge ui.Color
	wave, grain ui.Color
	ink, muted  ui.Color
	border      ui.Color
	shadow      ui.Color
}

// miroPaletteFor 把主题色混成纸张：浅色像暖白纸，深色像夜里的纸灯。
// border/shadow 直接取主题 token，由调用方传 cardShade，避免皮肤自己写死
// 黑色阴影。
func miroPaletteFor(t *ui.Theme, accent, cardShade ui.Color) miroPalette {
	paper := t.Surface.Mix(t.Background, 0.10).Mix(accent, 0.035)
	edge := t.Background.Mix(accent, 0.015)
	wave := accent.Mix(t.Text, 0.22).Alpha(0.13)
	if t.Dark {
		paper = t.Surface.Mix(t.Text, 0.055).Mix(accent, 0.05)
		edge = t.Background.Mix(t.Surface, 0.35)
		wave = accent.Mix(t.Text, 0.35).Alpha(0.18)
	}
	return miroPalette{
		paper:  paper.Alpha(0.94),
		edge:   edge.Alpha(0.92),
		wave:   wave,
		grain:  t.Text.Alpha(0.035),
		ink:    t.Text,
		muted:  t.TextMuted,
		border: t.Border,
		shadow: cardShade,
	}
}

// npMiroPane 画米偌皮肤。
func (s *Shell) npMiroPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	t := c.Theme()
	pal := miroPaletteFor(t, accent, s.pal.cardShade)
	still := c.Preferences().ReduceMotion || s.motionLevel == motionOff
	playing := s.npPlaying()
	inset := max(float32(12), min(w*0.045, 52))
	cardW := max(float32(220), w-2*inset)
	cardH := max(float32(180), h-108)

	ui.Box(c).Fill().Padding(6, inset, 6, inset).Children(func() {
		card := ui.Box(c).Fill().Radius(PaneRadius).
			Border(1, pal.border).
			Shadow(0, 24, 52, -20, pal.shadow)
		card.Children(func() {
			paper := ui.Box(c).Fill().Radius(PaneRadius).Clip()
			paper.Draw(func(p *ui.Painter, r ui.Rect) {
				s.miroPaintPaper(p, r, pal, playing && !still)
			})
			paper.Children(func() {
				s.miroContent(c, pos, accent, pal, cardW, cardH, still)
			})
		})
	})
}

// miroContent 是纸面内的页眉、歌词、页脚与播放控件。
func (s *Shell) miroContent(c *ui.Context, pos time.Duration, accent ui.Color, pal miroPalette, cardW, cardH float32, still bool) {
	t := c.Theme()
	ink := pal.ink
	padX := clampF32(cardW*0.05, 20, 48)
	showTitle := cardW >= 520
	song := s.nowPlaying

	ui.Row(c).Absolute().Left(padX).Right(padX).Top(14).Height(26).
		AlignItems(ui.Center).PassThrough().Children(func() {
		ui.Text(c, "米偌  ·  MIRO").FontSize(10.5).FontWeight(600).LetterSpacing(1.2).
			TextColor(ink.Alpha(0.52)).SingleLine()
		ui.Spacer(c).Grow(1)
		if showTitle {
			ui.Text(c, songTitle(song)).FontSize(12).FontWeight(600).TextColor(ink.Alpha(0.52)).
				SingleLine().MaxLines(1).Shrink(1).MinWidth(0)
		}
	})
	ui.Box(c).Absolute().Left(padX).Right(padX).Top(46).Height(1).
		Background(t.Border.Alpha(0.8)).PassThrough()

	mainBottom := float32(50)
	footBottom := float32(16)
	if !s.npCalm {
		mainBottom = 116
		footBottom = 86
	}
	ui.Box(c).Absolute().Left(padX).Right(padX).Top(58).Bottom(mainBottom).Clip().
		Children(func() {
			s.miroLyrics(c, pos, accent, ink, pal.muted, cardW-2*padX, cardH-58-mainBottom, still)
		})

	// 页脚：页码 + 短横线 + 歌手，沿用 Folia 的题注层次。
	page := ""
	if i := s.lyricIndexAt(pos); i >= 0 {
		page = fmt.Sprintf("%02d", i+1)
	}
	ui.Row(c).Absolute().Left(padX).Right(padX).Bottom(footBottom).Height(18).
		AlignItems(ui.Center).Gap(10).PassThrough().Children(func() {
		if page != "" {
			ui.Text(c, page).FontSize(12).FontWeight(600).TextColor(accent.Alpha(0.72)).SingleLine()
			ui.Box(c).Width(18).Height(1).Background(accent.Alpha(0.55)).PassThrough()
		}
		if artists := joinArtists(song.Artists); artists != "" {
			ui.Text(c, artists).FontSize(11).TextColor(ink.Alpha(0.42)).SingleLine().
				Shrink(1).MinWidth(0)
		}
	})

	if !s.npCalm {
		ui.Column(c).Absolute().Left(padX + 6).Right(padX + 6).Bottom(6).Gap(2).
			PassThrough().Children(func() {
			s.npScrub(c, pos, accent, ink)
			s.npTransport(c, ink)
		})
	}
}

// miroLyrics 画当前句（逐字写出）与前后弱化句、翻译行。
func (s *Shell) miroLyrics(c *ui.Context, pos time.Duration, accent, ink, muted ui.Color, contentW, contentH float32, still bool) {
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		msg := "暂无歌词"
		if s.lyricsState == stateLoading {
			msg = "歌词加载中…"
		}
		ui.Column(c).Fill().Center().Gap(6).Children(func() {
			ui.Text(c, msg).FontSize(16).FontWeight(600).TextColor(ink.Alpha(0.48))
			ui.Text(c, "播放一首歌，歌词会一笔一笔写到纸上").FontSize(12).
				TextColor(ink.Alpha(0.28)).TextAlign(ui.Center).Wrap().MaxWidth(contentW * 0.8)
		})
		return
	}
	lines := s.lyricDoc.Lines
	cur := s.lyricIndexAt(pos)
	if cur < 0 || cur >= len(lines) {
		return
	}
	line := lines[cur]
	nextAt := time.Duration(0)
	if cur+1 < len(lines) {
		nextAt = lines[cur+1].At
	} else if dur := s.playerDuration(); dur > line.At {
		nextAt = dur
	} else {
		nextAt = line.At + 6*time.Second
	}
	maxW := max(float32(60), contentW*0.94)
	currentMaxH, _, _ := miroContentBudget(contentH)
	maxH := max(float32(50), currentMaxH)
	s.miroPrepare(c, line, cur, maxW, maxH, contentH, nextAt)

	ctxSize := clampF32(s.npMiro.layout.Size*0.48, 12, 19)
	prevDepth, nextDepth := miroContextDepth(contentW, contentH)
	prev, next := miroContextLines(lines, cur, max(prevDepth, nextDepth))
	gap := clampF32(s.npMiro.layout.Size*0.35, 8, 18)
	baseNow := c.Now()
	playing := s.npPlaying()

	ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).Gap(gap).Children(func() {
		for _, ctxLine := range prev {
			ui.Text(c, ctxLine.Text).FontSize(ctxSize).FontWeight(500).
				TextColor(ink.Alpha(0.32)).TextAlign(ui.Center).Wrap().
				Width(contentW * 0.84).MaxLines(2).MaxHeight(ctxSize * 2.5)
		}
		ui.Box(c).Width(contentW).Height(s.npMiro.blockH).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawPos := pos
				if playing && !still {
					if d := p.Now().Sub(baseNow); d > 0 {
						drawPos += d
					}
					p.AnimationFrameRate(30)
				}
				s.miroDrawLine(p, r, drawPos, still, accent, ink, muted)
			})
		for _, ctxLine := range next {
			ui.Text(c, ctxLine.Text).FontSize(ctxSize).FontWeight(500).
				TextColor(ink.Alpha(0.26)).TextAlign(ui.Center).Wrap().
				Width(contentW * 0.84).MaxLines(2).MaxHeight(ctxSize * 2.5)
		}
	})

	// 下一句到来时重建当前页（选行/淡入淡出需要新的时间窗）。
	if playing && cur+1 < len(lines) {
		if wait := lines[cur+1].At - pos; wait > 0 {
			c.After(min(wait+20*time.Millisecond, 250*time.Millisecond))
		}
	}
}

// miroPrepare 在需要时重排当前句，并把逐字时间、翻译字号与行高缓存下来。
func (s *Shell) miroPrepare(c *ui.Context, line LyricLine, index int, maxW, maxH, contentH float32, nextAt time.Duration) {
	st := &s.npMiro
	key := miroLayoutKey{
		song: s.nowPlaying.ID, text: line.Text, translation: line.Translation,
		romanization: line.Romanization, font: appFontFamily,
		index: index, words: len(line.Words), at: line.At, next: nextAt,
		wordHash: miroWordHash(line.Words), w: maxW, h: maxH, contentH: contentH, fontSize: c.Theme().FontSize,
	}
	if st.layoutKey == key {
		return
	}
	st.layoutKey = key
	display := miroDisplayText(line)
	clusters := miroGraphemes(display)
	metrics := make([]miroGlyphMetric, 0, len(clusters))
	for _, ch := range clusters {
		em := float32(0.32)
		if strings.TrimSpace(ch) != "" {
			w, _ := c.MeasureText(0, miroSpan(ch, 100, miroGlyphWeight, ui.Transparent))
			em = w / 100
			if em <= 0.02 {
				em = 0.55
			}
		}
		metrics = append(metrics, miroGlyphMetric{Ch: ch, Em: em})
	}
	seed := lineSeed(line.Text, index)
	st.layout = miroFitLine(metrics, maxW, maxH, seed)
	st.times = miroGlyphTimes(line, nextAt)
	st.page = miroPageFor(line.At, nextAt)
	st.lineAt = line.At
	st.translation = line.Translation
	st.romanization = line.Romanization
	_, transCap, romCap := miroContentBudget(contentH)
	st.transSize = clampF32(st.layout.Size*0.42, 12.5, 20)
	st.transH, st.transW = 0, 0
	st.wrapW = maxW
	if strings.TrimSpace(st.translation) != "" {
		st.transW, st.transH = c.MeasureText(maxW, miroSpan(st.translation, st.transSize, 500, ui.Transparent))
		st.transH = min(st.transH, min(transCap, st.transSize*3.1))
	}
	st.romSize = max(float32(11.5), st.transSize*0.88)
	st.romH, st.romW = 0, 0
	if strings.TrimSpace(st.romanization) != "" {
		st.romW, st.romH = c.MeasureText(maxW, miroSpan(st.romanization, st.romSize, 400, ui.Transparent))
		st.romH = min(st.romH, min(romCap, st.romSize*1.7))
	}
	st.blockH = st.layout.Height + st.layout.Size*0.22
	if st.transH > 0 {
		st.blockH += st.layout.Size*0.16 + st.transH
	}
	if st.romH > 0 {
		st.blockH += 4 + st.romH
	}
}

// miroWordHash 把逐字时间折成一个可比较的哈希，避免同一文本换词轴后
// 复用旧排版。
func miroWordHash(words []LyricWord) uint64 {
	h := uint64(1469598103934665603)
	for _, w := range words {
		h ^= uint64(w.At)
		h *= 1099511628211
		h ^= uint64(w.Duration)
		h *= 1099511628211
		for _, r := range w.Text {
			h ^= uint64(r)
			h *= 1099511628211
		}
	}
	return h
}

// lineSeed 用歌词内容与行号生成稳定的错落种子。
func lineSeed(text string, index int) uint64 {
	h := uint64(1469598103934665603)
	for _, r := range text {
		h ^= uint64(r)
		h *= 1099511628211
	}
	return h ^ uint64(index+1)*0x9e3779b97f4a7c15
}

func miroSpan(text string, size float32, weight int, color ui.Color) ui.Span {
	return ui.Span{Text: text, Font: appFontFamily, Size: size, Weight: weight, Color: color}
}

// miroDrawLine 画当前句的纸面文字：逐字书写、轻微旋转、下划线，以及翻译行。
func (s *Shell) miroDrawLine(p *ui.Painter, r ui.Rect, pos time.Duration, still bool, accent, ink, muted ui.Color) {
	st := &s.npMiro
	opacity, lift, zoom := miroPageMotion(st.page, pos, still)
	paused := !s.npPlaying()
	// 暂停在句首（elapsed=0）时淡入曲线是 0；给一个可读的下限，避免整页
	// 空白。播放中仍保留正常的 160ms 淡入。
	if paused && pos >= st.page.Start && pos < st.page.End {
		opacity = miroPausedOpacity(opacity)
	}
	if opacity <= 0.001 {
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Transform(ui.Translation(0, -lift).Then(ui.Scaling(zoom, zoom)), cx, cy, func() {
		for ri := range st.layout.Rows {
			row := &st.layout.Rows[ri]
			rowTop := r.Y + float32(ri)*st.layout.Size*miroLineHeight
			rowX := r.X + (r.W-row.Width)/2
			for gi := range row.Glyphs {
				g := &row.Glyphs[gi]
				if strings.TrimSpace(g.Ch) == "" {
					continue
				}
				prog := float32(1)
				if !still && g.Index < len(st.times) {
					if paused && pos <= st.lineAt {
						// 暂停正好落在句首：没有字已过起笔点，仍显示整句。
						prog = 1
					} else {
						gt := st.times[g.Index]
						prog = clamp01(float32(pos-st.lineAt-gt.Start) / float32(max(time.Millisecond, gt.Dur)))
					}
				}
				if prog <= 0 {
					continue
				}
				ease := miroEase(prog)
				alpha := miroAlphaStep(opacity * (0.08 + 0.92*ease))
				if alpha <= 0.003 {
					continue
				}
				dx := rowX + g.X
				dy := rowTop + g.Jitter + (1-ease)*st.layout.Size*0.18
				rot := g.Angle + (1-ease)*5.5
				gx, gy := dx+g.W*0.42, dy+st.layout.Size*0.55
				p.Transform(ui.Rotation(rot), gx, gy, func() {
					p.RichText(dx, dy, 0, miroSpan(g.Ch, st.layout.Size, miroGlyphWeight, ink.Alpha(alpha)))
				})
			}
			// 写完大半后，在行下画一道轻的手写线（错落下划线）。
			frac := miroRowWriteFraction(row, st.times, st.lineAt, pos, still)
			if frac > 0.30 {
				reveal := min(1, (frac-0.30)/0.55)
				s.miroUnderline(p, rowX, rowTop+st.layout.Size*1.08, row.Width*reveal,
					accent, opacity*reveal*0.62)
			}
		}
		// 翻译 / 音译行：始终保留，不因当前句弱化而消失。
		y := r.Y + st.layout.Height + st.layout.Size*0.18
		if st.translation != "" && st.transH > 0 {
			span := miroSpan(st.translation, st.transSize, 500, muted.Alpha(opacity*0.92))
			x := r.X + (r.W-st.transW)/2
			p.Clip(ui.Rect{X: r.X, Y: y, W: r.W, H: st.transH}, 0, func() {
				p.RichText(x, y, st.wrapW, span)
			})
			y += st.transH + 4
		}
		if st.romanization != "" && st.romH > 0 {
			span := miroSpan(st.romanization, st.romSize, 400, muted.Alpha(opacity*0.68))
			x := r.X + (r.W-st.romW)/2
			p.Clip(ui.Rect{X: r.X, Y: y, W: r.W, H: st.romH}, 0, func() {
				p.RichText(x, y, st.wrapW, span)
			})
		}
	})
}

// miroPausedOpacity 给暂停中的当前页一个可读下限：句首的淡入曲线为 0，
// 但暂停时不应该整页空白。
func miroPausedOpacity(opacity float32) float32 {
	if opacity < 0.8 {
		return 0.8
	}
	return opacity
}

// miroAlphaStep 把透明度量化到 24 档，让逐字 RichText 的 span 缓存能在
// 相邻帧命中，避免每个字每帧都产生新的 RichText 测量项。
func miroAlphaStep(a float32) float32 {
	a = clamp01(a)
	if a >= 0.999 {
		return 1
	}
	return float32(math.Round(float64(a*24))) / 24
}

// miroRowWriteFraction 返回一行字写到第几成（0..1）。
func miroRowWriteFraction(row *miroRow, times []miroGlyphTime, lineAt, pos time.Duration, still bool) float32 {
	if still || len(row.Glyphs) == 0 {
		return 1
	}
	last := row.Glyphs[len(row.Glyphs)-1].Index
	if last >= len(times) {
		return 1
	}
	gt := times[last]
	return clamp01(float32(pos-lineAt-gt.Start) / float32(max(time.Millisecond, gt.Dur)))
}

// miroUnderline 画一道轻微起伏的手写线；Path 复用底层数组，不每帧新分配。
func (s *Shell) miroUnderline(p *ui.Painter, x, y, width float32, c ui.Color, alpha float32) {
	if width <= 2 || alpha <= 0 {
		return
	}
	path := &s.npMiro.underline
	path.Reset()
	steps := max(6, int(width/18))
	path.MoveTo(x, y)
	for i := 1; i <= steps; i++ {
		t := float32(i) / float32(steps)
		px := x + width*t
		py := y + float32(math.Sin(float64(t*math.Pi*2.6)))*1.2
		path.QuadTo(px-width/float32(steps)/2, py+0.8, px, py)
	}
	p.StrokePath(path, 2.6, c.Alpha(alpha*0.18))
	p.StrokePath(path, 1.1, c.Alpha(alpha))
}

// miroPaintPaper 画纸面渐变、纸纹与缓缓流动的细线。
func (s *Shell) miroPaintPaper(p *ui.Painter, r ui.Rect, pal miroPalette, animate bool) {
	if r.W <= 1 || r.H <= 1 {
		return
	}
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.32, Y: 0.26},
		Stops: []ui.GradientStop{
			{Color: pal.paper, At: 0},
			{Color: pal.edge, At: 1},
		},
	}, PaneRadius)
	st := &s.npMiro
	if st.grainRect != r {
		st.grainRect = r
		miroBuildGrain(&st.grain, r)
	}
	p.StrokePath(&st.grain, 0.6, pal.grain)

	t := float64(0)
	if animate {
		if st.waveBase.IsZero() {
			st.waveBase = p.Now()
		}
		t = p.Now().Sub(st.waveBase).Seconds()
		p.AnimationFrameRate(30)
	} else {
		st.waveBase = time.Time{}
	}
	st.wave.Reset()
	const lines = 16
	step := max(float32(16), r.W/52)
	for k := 0; k < lines; k++ {
		baseY := r.Y + r.H*(0.56+0.028*float32(k))
		amp := r.H * 0.011
		phase := float64(k) * 0.37
		st.wave.MoveTo(r.X, baseY)
		for x := step; x <= r.W; x += step {
			nx := float64(x / r.W)
			y := baseY +
				amp*float32(math.Sin(nx*math.Pi*4.2+t*0.62+phase)) +
				amp*0.42*float32(math.Sin(nx*math.Pi*7.4-t*0.91+phase*1.7))
			st.wave.LineTo(r.X+x, y)
		}
	}
	p.StrokePath(&st.wave, 1, pal.wave)
}

// miroBuildGrain 生成确定性的纸纹（短横线），只在尺寸变化时重建。
func miroBuildGrain(path *ui.Path, r ui.Rect) {
	path.Reset()
	seed := uint32(0x9e3779b9)
	next := func() float32 {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return float32(seed%1000) / 1000
	}
	for i := 0; i < 150; i++ {
		x := r.X + next()*r.W
		y := r.Y + next()*r.H
		l := 1 + next()*5
		path.MoveTo(x, y)
		path.LineTo(x+l, y+next()*0.7-0.35)
	}
}
