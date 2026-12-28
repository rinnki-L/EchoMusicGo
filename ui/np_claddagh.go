package ui

// 回环播放页皮肤（claddagh）：歌词沿倾斜的椭圆轨道推进，当前句在前端
// 放大并带柔和光晕，前后句沿弧线旋到背面渐隐。
//
// 参考 Folia 0.8.6 src/components/visualizer/claddagh/（AGPL-3.0）的构图：
// 每行字素按实测宽度铺在椭圆上、相邻行相隔半圈、长句压缩、演唱时环随
// 逐字进度转动。这里按 Cloudy 设计系统重写为纯 Go 2D 版本：只用椭圆
// 投影（字号/透明度/切线旋转）表现景深，不搬 React 的逐字 3D 变换、
// CSS filter 与背景抽象几何。窄窗降级为纵向堆叠（claddaghStackPane）。
//
// 歌词数据/进度沿用 shell 的 LyricDoc + lyricIndexAt + lyricLineSpans，不
// 另造解析。文本测量与弧长计划按 (文本,字号,字重,半径) 缓存在
// claddaghState 中，每帧只复用切片，不重复排版大段文字。

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// claddaghMetricsKey 缓存一次文本测量（字素宽度/高度）。
type claddaghMetricsKey struct {
	text   string
	size   float32
	weight int
}

type claddaghGlyphMetric struct {
	Text string
	W, H float32
}

type claddaghMetrics struct {
	Glyphs []claddaghGlyphMetric
}

// claddaghPlanKey 缓存一行字的弧长计划；半径参与缓存键，窗口缩放后重算。
type claddaghPlanKey struct {
	text   string
	size   float32
	weight int
	radius float32
}

// claddaghPaintGlyph 是一帧要画的字素（坐标相对皮肤内容区左上角）。
type claddaghPaintGlyph struct {
	Text      string
	X, Y      float32
	W, H      float32
	Size      float32
	Weight    int
	Color     ui.Color
	GlowColor ui.Color
	Rot       float32
	Scale     float32
	Glow      bool
}

// claddaghState 是回环皮肤的动画与文本缓存状态（每 Shell 一份）。
type claddaghState struct {
	song    string
	turn    float64 // 环当前转角（弧度）
	inited  bool
	last    time.Time
	metrics map[claddaghMetricsKey]claddaghMetrics
	plans   map[claddaghPlanKey]claddaghArcPlan

	trackGeom claddaghRingGeom
	track     [][2]float32

	frame []claddaghPaintGlyph // 复用缓冲，避免每帧分配大切片
}

// reset 换歌时清空文本缓存与旋转状态。
func (st *claddaghState) reset(song string) {
	st.song = song
	st.turn = 0
	st.inited = false
	st.last = time.Time{}
	st.metrics = nil
	st.plans = nil
	st.track = nil
	st.frame = st.frame[:0]
}

// step 把环转角缓动到 target；首次进入或关闭动效时直接落位。
func (st *claddaghState) step(now time.Time, target float64, animate bool) {
	if !st.inited {
		st.turn = target
		st.inited = true
		st.last = now
		return
	}
	if !animate {
		st.turn = target
		st.last = now
		return
	}
	// 拖动进度条跨越多句时直接落位，避免环把整首歌快速空转一遍
	// （Folia 对 |curr-prev|>1 也直接 set，不播弹簧）。
	if math.Abs(target-st.turn) > 2*math.Pi {
		st.turn = target
		st.last = now
		return
	}
	dt := now.Sub(st.last).Seconds()
	st.last = now
	if dt <= 0 || dt > 0.25 {
		dt = 1.0 / 60
	}
	k := 1 - math.Exp(-dt*9)
	st.turn += (target - st.turn) * k
	if math.Abs(target-st.turn) < 0.0008 {
		st.turn = target
	}
}

// npCladdaghPane 画回环皮肤。
func (s *Shell) npCladdaghPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	song := s.nowPlaying
	st := &s.npCladdagh
	if st.song != song.ID {
		st.reset(song.ID)
	}

	// 顶部歌名。
	ui.Column(c).Absolute().Left(0).Right(0).Top(18).Gap(2).Center().PassThrough().Children(func() {
		ui.Text(c, songTitle(song)).FontSize(15).FontWeight(700).TextColor(white.Alpha(0.85)).SingleLine()
		if artists := joinArtists(song.Artists); artists != "" {
			ui.Text(c, artists).FontSize(12).TextColor(white.Alpha(0.55)).SingleLine()
		}
	})

	// npBody 传的是播放页整窗高（含 96 顶栏）；回环的坐标都相对顶栏
	// 之下的内容区，必须扣掉 96，否则环心会整体下移、最小高度时译文
	// 压到底部控件上。
	contentH := max(float32(1), h-96)
	narrow := claddaghNarrow(w, contentH)
	geom := claddaghGeomFor(w, contentH)
	// 无封面时 npAccent 是中性深灰；回环要发光，用它会让当前句看不清。
	// 亮度不足时退回 Cloudy 主题强调色，保证「当前句在前方」始终醒目。
	lamp := claddaghLamp(accent, c.Theme().Accent)
	s.claddaghBackdrop(c, lamp, geom, white, song.CoverURL, !narrow)

	switch {
	case s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0:
		s.claddaghEmpty(c, white)
	case narrow:
		s.claddaghStackPane(c, pos, lamp, w, contentH, white)
	default:
		s.claddaghRingPane(c, pos, lamp, w, contentH, white)
	}

	// 底部进度 + 控件（与 KTV 一致）。
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 96, 16, 96).Gap(6).
		PassThrough().Children(func() {
		s.npScrub(c, pos, lamp, white)
		s.npTransport(c, white)
	})
}

// claddaghLamp 选回环的强调色：封面主色足够亮就用它，否则退回主题强调色。
func claddaghLamp(coverAccent, themeAccent ui.Color) ui.Color {
	lum := (0.2126*float32(coverAccent.R) + 0.7152*float32(coverAccent.G) + 0.0722*float32(coverAccent.B)) / 255
	if lum < 0.35 {
		return themeAccent
	}
	return coverAccent
}

// claddaghBackdrop 画背景柔光、椭圆轨道、中心唱片与当前句的暖光。
func (s *Shell) claddaghBackdrop(c *ui.Context, accent ui.Color, g claddaghRingGeom,
	white ui.Color, coverURL string, withRing bool) {
	st := &s.npCladdagh
	if withRing && (st.trackGeom != g || len(st.track) == 0) {
		st.trackGeom = g
		st.track = claddaghRingTrack(g, 96)
	}
	ui.Box(c).Key("np-claddagh-backdrop").Absolute().Left(0).Top(0).FillWidth().FillHeight().
		PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		ww, hh := max(r.W, 1), max(r.H, 1)
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: float32(g.cx) / ww, Y: float32(g.cy) / hh},
			Radius: max(ww, hh) * 0.55,
			Stops: []ui.GradientStop{
				{Color: accent.Alpha(0.13), At: 0},
				{Color: accent.Alpha(0.03), At: 0.55},
				{Color: accent.Alpha(0), At: 1},
			},
		}, 0)
		if !withRing {
			return
		}
		// 中轴线：一条随椭圆倾斜的极淡高光。
		p.Transform(ui.Rotation(float32(g.tilt)), float32(g.cx), float32(g.cy), func() {
			p.Line(float32(g.cx-g.rx*0.82), float32(g.cy), float32(g.cx+g.rx*0.82), float32(g.cy), 1, white.Alpha(0.055))
		})
		if len(st.track) > 1 {
			p.StrokePolyline(st.track, 7, accent.Alpha(0.03))
			p.StrokePolyline(st.track, 1.1, white.Alpha(0.09))
		}
		// 当前句前端的暖光晕。
		fx, fy := g.point(0)
		gr := float32(g.font) * 3.4
		p.FillRadialGradient(ui.Rect{X: float32(fx) - gr, Y: float32(fy) - gr, W: 2 * gr, H: 2 * gr},
			ui.RadialGradient{Radius: gr, Stops: []ui.GradientStop{
				{Color: accent.Alpha(0.12), At: 0},
				{Color: accent.Alpha(0), At: 1},
			}}, 0)
		// 中心唱片/封面意象：无封面时也画成一张有纹路的黑胶，而不是黑洞。
		discR := clampF32(float32(g.ry*1.30), 40, 96)
		disc := ui.Rect{X: float32(g.cx) - discR, Y: float32(g.cy) - discR, W: 2 * discR, H: 2 * discR}
		p.Fill(disc, ui.RGBA(12, 13, 17, 0.72), discR)
		if bmp := s.covers.get(coverURL); bmp != nil {
			p.Clip(disc, discR, func() { p.Image(bmp, disc, ui.Cover) })
			p.Fill(disc, ui.RGBA(6, 7, 10, 0.58), discR)
		} else if coverURL != "" {
			s.covers.request(coverURL)
		}
		p.FillConicGradient(disc, ui.ConicGradient{Angle: 24, Stops: []ui.GradientStop{
			{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.07), At: 0.12},
			{Color: white.Alpha(0), At: 0.26}, {Color: white.Alpha(0), At: 0.55},
			{Color: white.Alpha(0.05), At: 0.64}, {Color: white.Alpha(0), At: 0.8},
		}}, discR)
		for i := 1; i <= 5; i++ {
			rr := discR * (0.22 + 0.13*float32(i))
			p.Stroke(ui.Rect{X: float32(g.cx) - rr, Y: float32(g.cy) - rr, W: 2 * rr, H: 2 * rr},
				white.Alpha(0.035), rr, 1)
		}
		p.Stroke(disc, white.Alpha(0.12), discR, 1)
		hole := max(float32(2), discR*0.045)
		p.Fill(ui.Rect{X: float32(g.cx) - hole, Y: float32(g.cy) - hole, W: 2 * hole, H: 2 * hole},
			ui.RGBA(10, 10, 12, 0.9), hole)
	})
}

// claddaghRingTrack 采样一圈椭圆，返回绝对坐标点列（缓存用）。
func claddaghRingTrack(g claddaghRingGeom, n int) [][2]float32 {
	if n < 8 {
		n = 8
	}
	pts := make([][2]float32, n+1)
	for i := 0; i <= n; i++ {
		theta := 2 * math.Pi * float64(i) / float64(n)
		x, y := g.point(theta)
		pts[i] = [2]float32{float32(x), float32(y)}
	}
	return pts
}

// claddaghEmpty 是空歌词态：保留暗淡的环与中心唱片，只给一句提示。
func (s *Shell) claddaghEmpty(c *ui.Context, white ui.Color) {
	ui.Column(c).Absolute().Left(0).Right(0).Top(56).Bottom(122).Center().Gap(10).Children(func() {
		ui.Text(c, "暂无歌词").FontSize(18).FontWeight(600).TextColor(white.Alpha(0.58))
		ui.Text(c, "播放一首带歌词的歌，回环会随旋律转起来").FontSize(12).
			TextColor(white.Alpha(0.36)).TextAlign(ui.Center)
	})
}

// claddaghRingPane 画宽屏的环形歌词。contentH 是顶栏之下的内容区高度。
func (s *Shell) claddaghRingPane(c *ui.Context, pos time.Duration, accent ui.Color, w, contentH float32, white ui.Color) {
	st := &s.npCladdagh
	geom := claddaghGeomFor(w, contentH)
	lines := s.lyricDoc.Lines
	cur := s.lyricIndexAt(pos)
	if cur < 0 {
		cur = 0
	}
	nextAt := time.Duration(0)
	if cur+1 < len(lines) {
		nextAt = lines[cur+1].At
	}
	progress := claddaghLineProgress(lines[cur], nextAt, pos)
	curMetrics := s.claddaghMetricsFor(c, lines[cur].Text, geom.font, 800)
	curPlan := s.claddaghPlanFor(curMetrics, lines[cur].Text, geom.font, 800, float32(geom.rx), geom.font*0.04)
	target := float64(cur)*claddaghLinePitch + claddaghWordTurn(progress, curPlan.Span)
	playing := s.npPlaying()
	still := !playing || c.Preferences().ReduceMotion || s.motionLevel == motionOff
	st.step(c.Now(), target, playing && !still)

	s.claddaghBuildFrame(c, lines, cur, pos, accent, white, geom)
	ui.Box(c).Key("np-claddagh-glyphs").Absolute().Left(0).Top(0).FillWidth().FillHeight().
		PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		for _, g := range st.frame {
			if g.Glow {
				p.Transform(ui.Rotation(g.Rot).Then(ui.Scaling(g.Scale*1.22, g.Scale*1.22)), g.X, g.Y, func() {
					p.RichText(g.X-g.W/2, g.Y-g.H/2, 0,
						ui.Span{Text: g.Text, Size: g.Size, Weight: g.Weight, Color: g.GlowColor})
				})
			}
			p.Transform(ui.Rotation(g.Rot).Then(ui.Scaling(g.Scale, g.Scale)), g.X, g.Y, func() {
				p.RichText(g.X-g.W/2, g.Y-g.H/2, 0,
					ui.Span{Text: g.Text, Size: g.Size, Weight: g.Weight, Color: g.Color})
			})
		}
	})

	// 当前句译文/音译：放在环的下方居中，保证窄字号也读得清。
	if cur >= 0 && cur < len(lines) {
		s.claddaghSubtitle(c, lines[cur], geom, w, white)
	}
	// still 只决定「缓动还是直接落位」，不决定是否重绘：ReduceMotion /
	// motionOff / 静态背景下歌词仍要随播放进度更新。
	if playing {
		c.After(33 * time.Millisecond)
	}
}

// claddaghBuildFrame 把当前句及前后句的字素排进复用缓冲。
func (s *Shell) claddaghBuildFrame(c *ui.Context, lines []LyricLine, cur int, pos time.Duration,
	accent, white ui.Color, g claddaghRingGeom) {
	st := &s.npCladdagh
	st.frame = st.frame[:0]
	sinT, cosT := math.Sincos(g.tilt * math.Pi / 180)
	from := max(0, cur-1)
	to := min(len(lines)-1, cur+1)
	for i := from; i <= to; i++ {
		line := lines[i]
		weight := 600
		if i == cur {
			weight = 800
		}
		metrics := s.claddaghMetricsFor(c, line.Text, g.font, weight)
		if len(metrics.Glyphs) == 0 {
			continue
		}
		plan := s.claddaghPlanFor(metrics, line.Text, g.font, weight, float32(g.rx), g.font*0.04)
		lineOp := claddaghLineOpacity(i, cur, st.turn)
		if lineOp <= 0.01 {
			continue
		}
		sungCount := 0
		hasWords := len(line.Words) > 0
		if i == cur && hasWords {
			sung, _ := lyricLineSpans(line, pos)
			sungCount = len([]rune(sung))
		}
		for j, gm := range metrics.Glyphs {
			if strings.TrimSpace(gm.Text) == "" {
				continue
			}
			theta := float64(i)*claddaghLinePitch + plan.Angles[j] - st.turn
			depth, dscale, dop := claddaghDepth(theta)
			op := lineOp * dop
			if i != cur {
				op *= 0.62
			}
			if op <= 0.02 {
				continue
			}
			sf := 0.35 + 0.65*math.Pow(float64(depth), 1.2)
			x0 := math.Sin(theta) * g.rx * sf
			y0 := math.Cos(theta) * g.ry
			x := float64(g.cx) + x0*cosT - y0*sinT
			y := float64(g.cy) + x0*sinT + y0*cosT
			dx := math.Cos(theta) * g.rx * sf
			dy := -math.Sin(theta) * g.ry
			tangent := claddaghReadableAngle(math.Atan2(dx*sinT+dy*cosT, dx*cosT-dy*sinT) * 180 / math.Pi)
			scale := dscale * plan.Fit
			col := white.Alpha(0.88)
			glow := i == cur
			glowCol := accent.Alpha(0.10)
			if i == cur {
				col = white.Alpha(0.96)
				// 有逐字时只点亮已唱的字；纯 LRC 没有逐字数据，整句用 accent
				// 强调（与经典歌词页「整行高亮」的语义一致）。
				if !hasWords || j < sungCount {
					col = accent.Mix(white, 0.32)
					glowCol = accent.Mix(white, 0.12).Alpha(0.14)
				}
			}
			st.frame = append(st.frame, claddaghPaintGlyph{
				Text: gm.Text, X: float32(x), Y: float32(y), W: gm.W, H: gm.H,
				Size: g.font, Weight: weight, Color: col.Alpha(op),
				GlowColor: glowCol.Alpha(op), Rot: float32(tangent),
				Scale: scale, Glow: glow,
			})
		}
	}
}

// claddaghSubtitle 画当前句的译文/音译（读得清优先，不随环旋转）。
func (s *Shell) claddaghSubtitle(c *ui.Context, line LyricLine, g claddaghRingGeom, w float32, white ui.Color) {
	if line.Translation == "" && line.Romanization == "" {
		return
	}
	top := float32(g.cy+g.ry) + g.font*0.95
	ui.Column(c).Absolute().Left(w * 0.18).Width(w * 0.64).Top(top).Gap(2).
		AlignItems(ui.Center).PassThrough().Children(func() {
		if line.Translation != "" {
			ui.Text(c, line.Translation).FontSize(max(13, g.font*0.42)).FontWeight(500).
				TextColor(white.Alpha(0.62)).TextAlign(ui.Center).Wrap().MaxLines(2)
		}
		if line.Romanization != "" {
			ui.Text(c, line.Romanization).FontSize(max(11, g.font*0.34)).FontWeight(500).
				TextColor(white.Alpha(0.48)).TextAlign(ui.Center).Wrap().MaxLines(2)
		}
	})
}

// claddaghStackRow 是窄窗纵向布局里一行的实际高度（含按钮内边距与译文）。
type claddaghStackRow struct {
	pl       claddaghStackPlacement
	line     LyricLine
	size     float32
	maxLines int
	height   float32
}

// claddaghMeasureHeight 返回文本在给定宽度下的实际高度；maxLines>0 时按
// 单行高度上限截断，与元素 MaxLines 的显示保持一致。
func claddaghMeasureHeight(c *ui.Context, width float32, text string, size float32, weight, maxLines int) float32 {
	if text == "" {
		return 0
	}
	_, h := c.MeasureText(width, ui.Span{Text: text, Size: size, Weight: weight})
	if maxLines > 0 {
		_, one := c.MeasureText(0, ui.Span{Text: "Ag", Size: size, Weight: weight})
		if one > 0 && h > one*float32(maxLines) {
			h = one * float32(maxLines)
		}
	}
	return h
}

// claddaghStackPane 是窄窗的纵向歌词：按实际测量高度顺序排开，当前句居中
// 放大，前后句上下渐隐。长句/译文/音译换行会撑高本行并推开相邻行，不会
// 覆盖相邻行或底部控件。
func (s *Shell) claddaghStackPane(c *ui.Context, pos time.Duration, accent ui.Color, w, contentH float32, white ui.Color) {
	lines := s.lyricDoc.Lines
	cur := s.lyricIndexAt(pos)
	plan := claddaghStackPlan(cur, len(lines))
	const top, bottom = float32(56), float32(122)
	areaBottom := max(top, contentH-bottom)
	centerY := top + (areaBottom-top)/2
	rows := make([]claddaghStackRow, 0, len(plan))
	for _, pl := range plan {
		i := pl.Index
		line := lines[i]
		on := i == cur
		size := max(14, 20*pl.Scale)
		maxLines := 2
		weight := 500
		if on {
			size = max(22, 30*pl.Scale)
			weight = 800
			maxLines = 4
			if contentH < 520 {
				maxLines = 3
			}
		}
		h := claddaghMeasureHeight(c, w-80, line.Text, size, weight, maxLines)
		h += 8 // 按钮上下 Padding 各 4
		if on {
			if line.Translation != "" {
				h += 2 + claddaghMeasureHeight(c, w-96, line.Translation, 14, 500, 2)
			}
			if line.Romanization != "" {
				h += 2 + claddaghMeasureHeight(c, w-96, line.Romanization, 12, 500, 2)
			}
		}
		rows = append(rows, claddaghStackRow{pl: pl, line: line, size: size, maxLines: maxLines, height: h})
	}
	// 长句把行撑高后，先丢掉距离当前句最远的上下文行，保证整组不越界。
	for len(rows) > 1 {
		total := float32(0)
		for _, r := range rows {
			total += r.height
		}
		total += 6 * float32(len(rows)-1)
		if total <= areaBottom-top {
			break
		}
		far := 0
		for i := range rows {
			if npAbs32(float32(rows[i].pl.Index-cur)) > npAbs32(float32(rows[far].pl.Index-cur)) {
				far = i
			}
		}
		rows = append(rows[:far], rows[far+1:]...)
	}
	heights := make([]float32, len(rows))
	curSlot := 0
	for i, r := range rows {
		heights[i] = r.height
		if r.pl.Index == cur {
			curSlot = i
		}
	}
	tops := claddaghStackTops(heights, curSlot, centerY, 6, top, areaBottom)
	for i, r := range rows {
		rowH := r.height
		rowTop := tops[i]
		b := ui.ButtonBase(c).Key("np-claddagh-stack-line-"+strconv.Itoa(r.pl.Index)).
			Absolute().Left(24).Top(rowTop).Width(w-48).Height(rowH).Padding(4, 8).
			Radius(10).Label(r.line.Text).Opacity(r.pl.Opacity)
		if b.Hovered() && r.pl.Index != cur {
			b = b.Background(white.Alpha(0.06))
		}
		line := r.line
		on := r.pl.Index == cur
		size := r.size
		maxLines := r.maxLines
		b.Children(func() {
			ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).Gap(2).Children(func() {
				if on {
					ui.RichText(c, claddaghLineSpans(line, pos, accent, white)...).
						Width(w - 80).FontSize(size).FontWeight(800).TextAlign(ui.Center).Wrap().MaxLines(maxLines)
				} else {
					ui.Text(c, line.Text).Width(w - 80).FontSize(size).
						FontWeight(500).TextColor(white.Alpha(0.82)).TextAlign(ui.Center).Wrap().MaxLines(maxLines)
				}
				if on && line.Translation != "" {
					ui.Text(c, line.Translation).Width(w - 96).FontSize(14).FontWeight(500).
						TextColor(white.Alpha(0.58)).TextAlign(ui.Center).Wrap().MaxLines(2)
				}
				if on && line.Romanization != "" {
					ui.Text(c, line.Romanization).Width(w - 96).FontSize(12).FontWeight(500).
						TextColor(white.Alpha(0.46)).TextAlign(ui.Center).Wrap().MaxLines(2)
				}
			})
		})
		if b.Clicked() && s.player != nil {
			s.player.Seek(line.At)
		}
	}
	// 窄窗同样需要随播放进度重绘：still（ReduceMotion/motionOff）只影响
	// 是否存在缓动，不影响歌词高亮与滚动进度的推进。
	if s.npPlaying() {
		c.After(80 * time.Millisecond)
	}
}

// claddaghLineSpans 把当前句按逐字进度拆成已唱（accent）/未唱（白）。
func claddaghLineSpans(line LyricLine, pos time.Duration, accent, white ui.Color) []ui.Span {
	sung, _ := lyricLineSpans(line, pos)
	sungCount := len([]rune(sung))
	runes := []rune(line.Text)
	hasWords := len(line.Words) > 0
	spans := make([]ui.Span, 0, len(runes))
	for j, r := range runes {
		col := white.Alpha(0.92)
		// 纯 LRC 没有逐字数据时整句算已唱，与宽屏环形视图一致。
		if !hasWords || j < sungCount {
			col = accent.Mix(white, 0.30)
		}
		spans = append(spans, ui.Span{Text: string(r), Color: col, Weight: 800})
	}
	return spans
}

// claddaghMetricsFor 取（或测量并缓存）一行字的字素尺寸。
func (s *Shell) claddaghMetricsFor(c *ui.Context, text string, size float32, weight int) claddaghMetrics {
	st := &s.npCladdagh
	key := claddaghMetricsKey{text: text, size: size, weight: weight}
	if m, ok := st.metrics[key]; ok {
		return m
	}
	if st.metrics == nil {
		st.metrics = make(map[claddaghMetricsKey]claddaghMetrics)
	}
	if len(st.metrics) >= 48 {
		clear(st.metrics)
	}
	chars := make([]string, 0, len([]rune(text)))
	for _, r := range text {
		chars = append(chars, string(r))
	}
	glyphs := make([]claddaghGlyphMetric, 0, len(chars))
	for _, ch := range chars {
		w, h := c.MeasureText(0, ui.Span{Text: ch, Size: size, Weight: weight})
		glyphs = append(glyphs, claddaghGlyphMetric{Text: ch, W: w, H: h})
	}
	m := claddaghMetrics{Glyphs: glyphs}
	st.metrics[key] = m
	return m
}

// claddaghPlanFor 取（或计算并缓存）一行字的弧长计划。
func (s *Shell) claddaghPlanFor(m claddaghMetrics, text string, size float32, weight int, radius, spacing float32) claddaghArcPlan {
	st := &s.npCladdagh
	key := claddaghPlanKey{text: text, size: size, weight: weight, radius: radius}
	if p, ok := st.plans[key]; ok {
		return p
	}
	if st.plans == nil {
		st.plans = make(map[claddaghPlanKey]claddaghArcPlan)
	}
	if len(st.plans) >= 48 {
		clear(st.plans)
	}
	widths := make([]float32, len(m.Glyphs))
	for i, g := range m.Glyphs {
		widths[i] = g.W
	}
	p := claddaghArcPlanFor(widths, spacing, radius, claddaghMaxArcSpan)
	st.plans[key] = p
	return p
}
