package ui

// 心象（Cadenza）播放页皮肤（对齐 Folia 0.8.6 cadenza「Mindscape」的意象，
// 按 Cloudy 设计系统做拼贴化实现）：
//   - 当前句做成大字号字块，居中并随句子做小幅偏置；
//   - 前后句拆成小字块散落在四周，前句偏左、后句偏右，窄窗退化为纵向堆叠；
//   - 封面色（accent，来自封面主色）参与背景渐变、光晕与字块点缀；
//   - 当前句保留逐字「已唱」着色，译文/音译作为同一字块的次要行；
//   - 参考 Folia 的背景几何线与焦点光圈，但不做逐字 DOM/canvas 双绘、
//     手写笔画与逐帧碰撞测量。
//
// 文本测量与落点由 cadenzaState 缓存：只有歌曲/行/画布尺寸/译文变化时才重排，
// 每帧只复用已算好的块与 spans 缓冲。

import (
	"math"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// cadenzaBlockKind 区分上下文碎片的来源。
type cadenzaBlockKind int

const (
	cadenzaPrevLine cadenzaBlockKind = iota
	cadenzaNextLine
)

// cadenzaBlock 是计划里的一块文字及其落点。
type cadenzaBlock struct {
	Text     string
	Kind     cadenzaBlockKind
	Spot     cadenzaSpot
	Font     float32
	MaxLines int
}

// cadenzaPlan 是一句歌词在某一画布尺寸下的完整排版结果。
type cadenzaPlan struct {
	X, Y, W, H float32
	Hero       cadenzaBlock
	HeroLine   LyricLine
	HeroGlyphs []string
	HeroMax    int
	HeroPadX   float32
	HeroPadY   float32
	Trans      string
	Roman      string
	TransFont  float32
	Frags      []cadenzaBlock
}

// cadenzaKey 是缓存键：这些字段任一变化都需要重新测量/排布。
type cadenzaKey struct {
	Song      string
	Gen       uint64
	Cur       int
	Count     int
	W, H      float32
	Font      string
	At        int64
	TextSig   uint64
	TransSig  uint64
	RomanSig  uint64
	WordCount int
	WordsSig  uint64
	Offset    int64
}

// cadenzaState 是每 Shell 一份的心象排版缓存与每帧复用的 spans 缓冲。
type cadenzaState struct {
	key   cadenzaKey
	plan  cadenzaPlan
	ok    bool
	spans []ui.Span
}

// cadenzaPiece 是拆分后、尚未测量的一个上下文碎片。
type cadenzaPiece struct {
	text string
	kind cadenzaBlockKind
	dist int
}

// npCadenzaPane 画心象皮肤。
func (s *Shell) npCadenzaPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	root := ui.Box(c).Fill().Clip()
	root.Children(func() {
		cadenzaBackdrop(c, accent)
		if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
			s.cadenzaHeader(c, w, white)
			cadenzaEmpty(c, white)
			s.cadenzaFooter(c, pos, accent, white)
			return
		}
		cur := s.lyricIndexAt(pos)
		if cur < 0 {
			cur = 0
		}
		plan := s.cadenzaPlanFor(c, cur, w, h)
		s.cadenzaGhostCover(c, w, h, pos)
		s.cadenzaDecor(c, plan, accent, white, pos)
		s.cadenzaFrags(c, plan, pos, white)
		s.cadenzaHero(c, plan, pos, accent, white)
		s.cadenzaHeader(c, w, white)
		s.cadenzaFooter(c, pos, accent, white)
	})
	s.cadenzaSchedule(c, pos)
}

// cadenzaBackdrop 画封面主色参与的深色渐变与两团柔光。
func cadenzaBackdrop(c *ui.Context, accent ui.Color) {
	ui.Box(c).Fill().PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		deep := ui.Hex("#0b0b0d")
		p.FillGradient(r, ui.LinearGradient{Angle: 155, Stops: []ui.GradientStop{
			{Color: deep.Mix(accent, 0.26), At: 0},
			{Color: deep.Mix(accent, 0.09), At: 0.52},
			{Color: deep, At: 1},
		}}, 0)
		p.FillRadialGradient(ui.Rect{
			X: r.X - r.W*0.10, Y: r.Y - r.H*0.22, W: r.W * 0.78, H: r.H * 0.82,
		}, ui.RadialGradient{
			Center: ui.Point{X: 0.48, Y: 0.46},
			Stops: []ui.GradientStop{
				{Color: accent.Alpha(0.20), At: 0},
				{Color: accent.Alpha(0), At: 1},
			},
		}, 0)
		p.FillRadialGradient(ui.Rect{
			X: r.X + r.W*0.36, Y: r.Y + r.H*0.34, W: r.W * 0.82, H: r.H * 0.78,
		}, ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: 0.5},
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0.05), At: 0},
				{Color: ui.RGBA(255, 255, 255, 0), At: 1},
			},
		}, 0)
	})
}

// cadenzaGhostCover 在背景右侧铺一张低透明度封面，作为「封面意象」。
func (s *Shell) cadenzaGhostCover(c *ui.Context, w, h float32, pos time.Duration) {
	if s.covers == nil {
		return
	}
	bm := s.covers.get(s.nowPlaying.CoverURL)
	if bm == nil {
		return
	}
	size := min(h*0.78, w*0.42)
	if size < 120 {
		return
	}
	drift := float32(0)
	if s.npPlaying() && s.motionLevel != motionOff && !c.Preferences().ReduceMotion {
		drift = float32(math.Sin(pos.Seconds()*0.08)) * 1.6
	}
	ui.Box(c).Absolute().Right(-size * 0.16).Top(-size * 0.20).Width(size).Height(size).
		Radius(PaneRadius).Opacity(0.12).Rotate(-7 + drift).PassThrough().Children(func() {
		ui.Image(c, bm).Width(size).Height(size).Fit(ui.Cover).Radius(PaneRadius)
	})
}

// cadenzaDecor 画焦点光圈与参考 Folia 的细线几何装饰（确定性、不测量）。
func (s *Shell) cadenzaDecor(c *ui.Context, plan *cadenzaPlan, accent, white ui.Color, pos time.Duration) {
	still := c.Preferences().ReduceMotion || s.motionLevel == motionOff || !s.npPlaying()
	ui.Box(c).Absolute().Left(plan.X).Top(plan.Y).Width(plan.W).Height(plan.H).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			// 当前句背后的焦点光圈（Folia 的「焦点字被光圈套住」意象）。
			hx, hy := cadenzaHaloCenter(r.X, r.Y, plan.X, plan.Y, plan.Hero.Spot)
			rad := max(plan.Hero.Spot.W, plan.Hero.Spot.H) * 0.38
			pulse := float32(1)
			if !still {
				pulse = 1 + 0.03*float32(math.Sin(pos.Seconds()*1.3))
			}
			rr := rad * pulse
			p.Stroke(ui.Rect{X: hx - rr*1.18, Y: hy - rr*1.18, W: rr * 2.36, H: rr * 2.36}, white.Alpha(0.05), rr*1.18, 1)
			p.Stroke(ui.Rect{X: hx - rr, Y: hy - rr, W: rr * 2, H: rr * 2}, accent.Alpha(0.22), rr, 1.2)
			// 低对比几何线：加号 / 菱形 / 三角，位置由句子种子决定。
			shapes := [5][3]float32{
				{0.09, 0.18, 18}, {0.88, 0.10, 26}, {0.06, 0.74, 16}, {0.93, 0.80, 22}, {0.82, 0.52, 12},
			}
			for i, sh := range shapes {
				cx := r.X + sh[0]*r.W
				cy := r.Y + sh[1]*r.H
				col := white.Alpha(0.045)
				if i%2 == 1 {
					col = accent.Alpha(0.10)
				}
				cadenzaDrawShape(p, cx, cy, sh[2], i%3, col)
			}
		})
}

// cadenzaDrawShape 画一个细线几何符号：0 加号、1 菱形、2 三角。
func cadenzaDrawShape(p *ui.Painter, cx, cy, size float32, kind int, col ui.Color) {
	h := size / 2
	switch kind {
	case 0:
		p.Line(cx-h, cy, cx+h, cy, 1, col)
		p.Line(cx, cy-h, cx, cy+h, 1, col)
	case 1:
		p.Line(cx, cy-h, cx+h, cy, 1, col)
		p.Line(cx+h, cy, cx, cy+h, 1, col)
		p.Line(cx, cy+h, cx-h, cy, 1, col)
		p.Line(cx-h, cy, cx, cy-h, 1, col)
	default:
		p.Line(cx-h, cy+h, cx, cy-h, 1, col)
		p.Line(cx, cy-h, cx+h, cy+h, 1, col)
		p.Line(cx+h, cy+h, cx-h, cy+h, 1, col)
	}
}

// cadenzaHeader 是左上角封面小图 + 歌名/歌手，右上角样式名。
func (s *Shell) cadenzaHeader(c *ui.Context, w float32, white ui.Color) {
	song := s.nowPlaying
	maxTitle := max(float32(120), w*0.42)
	ui.Row(c).Absolute().Left(24).Top(14).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(32, 32).Radius(MediaRadius).Children(func() {
			s.coverElem(c, song.CoverURL, 32, 32, CoverMedia)
		})
		ui.Column(c).Gap(1).Children(func() {
			ui.Text(c, songTitle(song)).FontSize(14).FontWeight(700).TextColor(white).
				SingleLine().MaxWidth(maxTitle)
			if artists := joinArtists(song.Artists); artists != "" {
				ui.Text(c, artists).FontSize(11.5).TextColor(white.Alpha(0.52)).SingleLine().MaxWidth(maxTitle)
			}
		})
	})
	if w >= 640 {
		ui.Row(c).Absolute().Right(24).Top(18).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "心象").FontSize(11).FontWeight(700).TextColor(white.Alpha(0.58))
			ui.Box(c).Width(22).Height(1).Background(white.Alpha(0.20))
			ui.Text(c, "CADENZA").FontSize(10).FontWeight(600).TextColor(white.Alpha(0.32))
		})
	}
}

// cadenzaEmpty 是空歌词态：水印字 + 说明，配色沿用 NP 的白色层级。
func cadenzaEmpty(c *ui.Context, white ui.Color) {
	ui.Column(c).Fill().Center().Gap(8).Children(func() {
		ui.Text(c, "心象").FontSize(72).FontWeight(800).TextColor(white.Alpha(0.06))
		ui.Text(c, "暂无歌词").FontSize(BodySize).TextColor(white.Alpha(0.45))
		ui.Text(c, "播放一首带歌词的歌曲，字块会在这里聚拢").FontSize(CaptionSize).TextColor(white.Alpha(0.28))
	})
}

// cadenzaHero 画当前句的大字块：逐字已唱着色、译文/音译次要行。
func (s *Shell) cadenzaHero(c *ui.Context, plan *cadenzaPlan, pos time.Duration, accent, white ui.Color) {
	spot := plan.Hero.Spot
	if !spot.Visible {
		return
	}
	since := cadenzaLineElapsed(plan.HeroLine, pos)
	k := cadenzaEntry(since, c, s)
	op := 0.25 + 0.75*k
	if pos < plan.HeroLine.At {
		op = 0.38
	}
	card := ui.Box(c).Absolute().Left(spot.X).Top(spot.Y).Width(spot.W).Height(spot.H).
		Radius(PaneRadius).
		Background(ui.Hex("#0b0b0d").Mix(accent, 0.14).Alpha(0.80)).
		Border(1, white.Alpha(0.09)).
		Rotate(spot.Rotate).Opacity(op).Translate(0, (1-k)*18).Clip()
	card.Children(func() {
		ui.Box(c).Absolute().Left(0).Top(14).Bottom(14).Width(3).Radius(2).
			Background(accent.Alpha(0.65)).PassThrough()
		ui.Column(c).Fill().Padding(plan.HeroPadY, plan.HeroPadX).Gap(7).
			Justify(ui.Center).Children(func() {
			if len(plan.HeroLine.Words) == 0 {
				// 纯 LRC 没有逐字时间：整行绘制，保留正常字距/连字。
				ui.Text(c, plan.Hero.Text).FontSize(plan.Hero.Font).FontWeight(800).
					TextColor(white).Wrap().MaxLines(plan.HeroMax)
			} else {
				spans := s.cadenzaHeroSpans(plan, pos, accent, white)
				ui.RichText(c, spans...).FontSize(plan.Hero.Font).FontWeight(800).
					Wrap().MaxLines(plan.HeroMax)
			}
			if plan.Trans != "" {
				ui.Text(c, plan.Trans).FontSize(plan.TransFont).FontWeight(500).
					TextColor(accent.Mix(white, 0.58)).Wrap().MaxLines(2)
			}
			if plan.Roman != "" {
				ui.Text(c, plan.Roman).FontSize(max(CaptionSize, plan.TransFont-1)).FontWeight(500).
					TextColor(white.Alpha(0.55)).Wrap().MaxLines(2)
			}
		})
	})
}

// cadenzaHeroSpans 复用 spans 缓冲，只按播放位置改每个字的颜色。
func (s *Shell) cadenzaHeroSpans(plan *cadenzaPlan, pos time.Duration, accent, white ui.Color) []ui.Span {
	st := &s.npCadenza
	n := len(plan.HeroGlyphs)
	if cap(st.spans) < n {
		st.spans = make([]ui.Span, n)
	} else {
		st.spans = st.spans[:n]
	}
	sungCount := 0
	if len(plan.HeroLine.Words) > 0 {
		sung, _ := lyricLineSpans(plan.HeroLine, pos)
		sungCount = utf8.RuneCountInString(sung)
	}
	sungCol := accent.Mix(white, 0.40)
	for j, glyph := range plan.HeroGlyphs {
		col := white
		if j < sungCount {
			col = sungCol
		}
		st.spans[j] = ui.Span{Text: glyph, Color: col, Weight: 800}
	}
	return st.spans
}

// cadenzaFrags 画散落的前后句小字块。
func (s *Shell) cadenzaFrags(c *ui.Context, plan *cadenzaPlan, pos time.Duration, white ui.Color) {
	since := cadenzaLineElapsed(plan.HeroLine, pos)
	for i := range plan.Frags {
		f := &plan.Frags[i]
		if !f.Spot.Visible {
			continue
		}
		k := cadenzaEntry(since-float64(i)*0.07, c, s)
		col := white.Alpha(0.46)
		bg := white.Alpha(0.045)
		if f.Kind == cadenzaNextLine {
			col = white.Alpha(0.62)
			bg = white.Alpha(0.06)
		}
		ui.Box(c).Absolute().Left(f.Spot.X).Top(f.Spot.Y).Width(f.Spot.W).Height(f.Spot.H).
			Radius(CardRadius).Background(bg).Border(1, white.Alpha(0.055)).
			Rotate(f.Spot.Rotate).Opacity(0.12+0.88*k).Translate(0, (1-k)*10).
			Padding(7, 10).Clip().Children(func() {
			ui.Text(c, f.Text).FontSize(f.Font).FontWeight(500).TextColor(col).
				Wrap().MaxLines(f.MaxLines)
		})
	}
}

// cadenzaFooter 是底部进度与播放控件（与 KTV/照片墙同一套）。
func (s *Shell) cadenzaFooter(c *ui.Context, pos time.Duration, accent, white ui.Color) {
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 96, 16, 96).Gap(6).
		PassThrough().Children(func() {
		s.npScrub(c, pos, accent, white)
		s.npTransport(c, white)
	})
}

// cadenzaSchedule 在开场动画期间逐帧刷新，稳定后只在下一句到来时重建。
func (s *Shell) cadenzaSchedule(c *ui.Context, pos time.Duration) {
	if !s.npPlaying() || s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		return
	}
	cur := s.lyricIndexAt(pos)
	if cur < 0 {
		// 第一句开始前：按剩余等待时间刷新，避免空转。
		if wait := s.lyricDoc.Lines[0].At - pos; wait > 0 {
			c.After(min(wait+20*time.Millisecond, 400*time.Millisecond))
		}
		return
	}
	since := pos - s.lyricDoc.Lines[cur].At
	if since >= 0 && since < 1200*time.Millisecond && !c.Preferences().ReduceMotion && s.motionLevel != motionOff {
		c.After(33 * time.Millisecond)
		return
	}
	if cur+1 < len(s.lyricDoc.Lines) {
		if wait := s.lyricDoc.Lines[cur+1].At - pos; wait > 0 {
			c.After(min(wait+20*time.Millisecond, 500*time.Millisecond))
		}
	}
}

// cadenzaLineElapsed 返回当前句已唱秒数；负数表示还没开唱。
func cadenzaLineElapsed(line LyricLine, pos time.Duration) float64 {
	return (pos - line.At).Seconds()
}

// cadenzaEntry 把「已唱秒数」换成 0..1 的入场进度；关动效时直接落定。
func cadenzaEntry(since float64, c *ui.Context, s *Shell) float32 {
	return cadenzaEntryProgress(since, c.Preferences().ReduceMotion || s.motionLevel == motionOff, s.npPlaying())
}

// cadenzaEntryProgress 是入场进度的纯函数：暂停、关动效或已超过 0.6s 时
// 一律落定，不能把半透明的中间态冻在屏幕上。
func cadenzaEntryProgress(since float64, still, playing bool) float32 {
	if still || !playing || since >= 0.6 {
		return 1
	}
	if since <= 0 {
		return 0
	}
	t := clamp01(float32(since) / 0.6)
	return 1 - (1-t)*(1-t)
}

// cadenzaPlanFor 取缓存；缓存失效时重新测量并排布。
func (s *Shell) cadenzaPlanFor(c *ui.Context, cur int, w, h float32) *cadenzaPlan {
	lines := s.lyricDoc.Lines
	if cur < 0 || cur >= len(lines) {
		cur = 0
	}
	line := lines[cur]
	key := cadenzaKey{
		Song: s.nowPlaying.ID, Gen: s.lyricsGen, Cur: cur, Count: len(lines),
		W: w, H: h, Font: appFontFamily, At: int64(line.At),
		TextSig: cadenzaHash(line.Text), TransSig: cadenzaHash(line.Translation),
		RomanSig: cadenzaHash(line.Romanization), WordCount: len(line.Words),
		WordsSig: cadenzaWordsHash(line.Words), Offset: s.lyricOffset,
	}
	st := &s.npCadenza
	if st.ok && st.key == key {
		return &st.plan
	}
	st.plan = s.buildCadenzaPlan(c, cur, w, h, line)
	st.key, st.ok = key, true
	return &st.plan
}

// buildCadenzaPlan 测量当前句/译文与上下文块，再交给纯布局 cadenzaScatter。
func (s *Shell) buildCadenzaPlan(c *ui.Context, cur int, w, h float32, line LyricLine) cadenzaPlan {
	lines := s.lyricDoc.Lines
	padX := max(float32(28), w*0.035)
	areaX := padX
	areaY := float32(54)
	areaW := max(float32(120), w-2*padX)
	areaH := max(float32(140), h-96-areaY-104)
	short := areaH < 300
	narrow := w < 640 || areaW < 520 || short

	heroPadX, heroPadY := float32(26), float32(22)
	if narrow {
		heroPadX, heroPadY = 18, 16
	}
	if short {
		heroPadX, heroPadY = 14, 10
	}
	heroMaxW := min(areaW, 760)
	if !narrow {
		heroMaxW = min(areaW*0.70, 760)
		if heroMaxW < 280 {
			heroMaxW = min(areaW, 280)
		}
	}
	innerW := max(float32(80), heroMaxW-2*heroPadX)
	font := cadenzaHeroFont(areaW, line.Text)
	maxHeroH := areaH * 0.58
	var textW, textH float32
	for i := 0; i < 6; i++ {
		textW, textH = c.MeasureText(innerW, ui.Span{Text: line.Text, Size: font, Weight: 800})
		if textH <= maxHeroH || font <= 20 {
			break
		}
		font = max(float32(20), font*0.90)
	}
	heroMax := max(2, int(math.Floor(float64((maxHeroH-2*heroPadY)/max(font*1.28, 1)))))
	contentW := textW
	contentH := textH * cadenzaTextMeasureSlop

	transFont := clampF32(font*0.42, CaptionSize, 20)
	transW, transH := float32(0), float32(0)
	romanW, romanH := float32(0), float32(0)
	if line.Translation != "" {
		transW, transH = c.MeasureText(innerW, ui.Span{Text: line.Translation, Size: transFont, Weight: 500})
		contentW = max(contentW, transW)
		contentH += transH*cadenzaTextMeasureSlop + 6
	}
	romanFont := max(CaptionSize, transFont-1)
	if line.Romanization != "" {
		romanW, romanH = c.MeasureText(innerW, ui.Span{Text: line.Romanization, Size: romanFont, Weight: 500})
		contentW = max(contentW, romanW)
		contentH += romanH*cadenzaTextMeasureSlop + 4
	}
	heroW := min(heroMaxW, max(contentW*cadenzaTextWidthSlop+2*heroPadX, min(areaW*0.42, 320)))
	// 卡片最终宽度可能比测量宽度窄：按最终内宽重测，避免译文在卡内多折行后溢出。
	if finalW := max(float32(80), heroW-2*heroPadX); finalW < innerW-0.5 {
		measureW := max(float32(80), finalW-2)
		_, textH = c.MeasureText(measureW, ui.Span{Text: line.Text, Size: font, Weight: 800})
		contentH = textH * cadenzaTextMeasureSlop
		if line.Translation != "" {
			_, transH = c.MeasureText(measureW, ui.Span{Text: line.Translation, Size: transFont, Weight: 500})
			contentH += transH*cadenzaTextMeasureSlop + 6
		}
		if line.Romanization != "" {
			_, romanH = c.MeasureText(measureW, ui.Span{Text: line.Romanization, Size: romanFont, Weight: 500})
			contentH += romanH*cadenzaTextMeasureSlop + 4
		}
	}
	contentH = min(contentH, maxHeroH)
	heroH := contentH + 2*heroPadY + 12
	if short {
		heroH = contentH + 2*heroPadY + 6
	}

	// 上下文碎片：前句由近到远，再后句；窄窗每侧只留最近一块。
	sideCap, maxDist, maxRunes := 3, 3, 26
	if narrow {
		sideCap, maxDist, maxRunes = 1, 1, 20
	}
	var prev, next []cadenzaPiece
	for d := 1; d <= maxDist && len(prev) < sideCap; d++ {
		i := cur - d
		if i < 0 {
			break
		}
		for _, part := range cadenzaSplitPhrase(lines[i].Text, maxRunes) {
			if len(prev) >= sideCap {
				break
			}
			prev = append(prev, cadenzaPiece{text: part, kind: cadenzaPrevLine, dist: d})
		}
	}
	for d := 1; d <= maxDist && len(next) < sideCap; d++ {
		i := cur + d
		if i >= len(lines) {
			break
		}
		for _, part := range cadenzaSplitPhrase(lines[i].Text, maxRunes) {
			if len(next) >= sideCap {
				break
			}
			next = append(next, cadenzaPiece{text: part, kind: cadenzaNextLine, dist: d})
		}
	}
	pieces := append(append(make([]cadenzaPiece, 0, len(prev)+len(next)), prev...), next...)

	fragMaxW := min(areaW*0.30, 320)
	if narrow {
		fragMaxW = areaW - 8
	}
	fragInner := max(float32(60), fragMaxW-20)
	sizes := make([]cadenzaSize, 0, len(pieces))
	frags := make([]cadenzaBlock, 0, len(pieces))
	for _, p := range pieces {
		font := max(CaptionSize, BodySize-float32(max(p.dist-1, 0))*0.5)
		if narrow {
			font = CaptionSize
		}
		tw, th := c.MeasureText(fragInner, ui.Span{Text: p.text, Size: font, Weight: 500})
		lineH := font * 1.32
		th = min(th, lineH*2)
		bw := min(fragMaxW, max(float32(120), tw+20))
		bh := th + 14
		sizes = append(sizes, cadenzaSize{W: bw, H: bh})
		frags = append(frags, cadenzaBlock{
			Text: p.text, Kind: p.kind, Font: font, MaxLines: 2,
		})
	}

	seed := float64(line.At/time.Millisecond)*0.013 + float64(cur)*0.71
	scatterIn := cadenzaScatterInput{
		W: areaW, H: areaH, Hero: cadenzaSize{W: heroW, H: heroH},
		Frags: sizes, PrevCount: len(prev), Seed: seed, Narrow: narrow,
	}
	heroSpot, spots := cadenzaScatter(scatterIn)
	// 宽窗环形与边缘兜底都放不下时，退回纵向堆叠，保证至少能看到上下文。
	if len(sizes) > 0 && !cadenzaAnyVisible(spots) {
		scatterIn.Narrow = true
		heroSpot, spots = cadenzaScatter(scatterIn)
	}
	heroSpot.X += areaX
	heroSpot.Y += areaY
	for i := range spots {
		spots[i].X += areaX
		spots[i].Y += areaY
		if i < len(frags) {
			frags[i].Spot = spots[i]
		}
	}

	glyphs := make([]string, 0, len([]rune(line.Text)))
	for _, r := range line.Text {
		glyphs = append(glyphs, string(r))
	}
	plan := cadenzaPlan{
		X: areaX, Y: areaY, W: areaW, H: areaH,
		Hero: cadenzaBlock{
			Text: line.Text, Kind: cadenzaPrevLine, Spot: heroSpot, Font: font, MaxLines: heroMax,
		},
		HeroLine: line, HeroGlyphs: glyphs, HeroMax: heroMax, HeroPadX: heroPadX, HeroPadY: heroPadY,
		Trans: line.Translation, Roman: line.Romanization, TransFont: transFont,
		Frags: frags,
	}
	return plan
}
