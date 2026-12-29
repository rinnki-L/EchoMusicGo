package ui

// 「浮名」播放页皮肤：把整首歌当成一篇文章排进多栏纸面，镜头跟着当前句
// 在文章里推移，前后句是错落的大小字块，背景是低对比的几何线框。
//
// 视觉参考 Folia 0.8.6 的 fume visualizer（AGPL-3.0）：文章布局、hero/body
// 字块、镜头推拉与几何背景都取自它的语义；这里按 Cloudy 设计系统与 MyGo
// 原生绘制重写，不搬 React/CSS/canvas，也不做逐字手写与逐帧测量。
//
// 歌词只读 shell 的 lyricDoc / lyricIndexAt / player.Position；排版缓存在
// npFume 里，窗口尺寸按 12 DIP 量化，只有歌曲、歌词文档、字体或尺寸跨档时
// 才重新测量。每帧只做可见块裁剪、几次渐变与当前块的 span 着色。

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// fumeLayoutKey 是文章布局缓存的输入；全部字段可比较，逐帧比较不分配。
type fumeLayoutKey struct {
	song      string
	doc       *LyricDoc
	w, h      float32
	font      string
	themeSize float32
	offset    int64
	gen       uint64
}

// fumeState 是「浮名」的布局、背景、镜头与可复用 span 缓冲（每 Shell 一份）。
type fumeState struct {
	key      fumeLayoutKey
	ok       bool
	article  fumeArticle
	backdrop fumeBackdrop
	cam      fumeCameraState
	spans    []ui.Span
}

// fumePalette 是文章纸面与墨色，全部从 Cloudy 主题 token 派生。
type fumePalette struct {
	base, paper ui.Color
	ink, muted  ui.Color
	line        ui.Color
	accentSoft  ui.Color
}

// fumePaletteFor 把主题混成一张纸：深色像夜里的纸，浅色像暖白纸；强调色
// 来自封面主色，只做低对比的底与几何线。
func fumePaletteFor(t *ui.Theme, accent ui.Color) fumePalette {
	base := t.Background
	var paper ui.Color
	if t.Dark {
		base = base.Mix(accent, 0.16)
		paper = t.Surface.Mix(accent, 0.05).Mix(base, 0.25)
	} else {
		base = base.Mix(accent, 0.10)
		paper = t.Surface.Mix(accent, 0.025)
	}
	return fumePalette{
		base:       base,
		paper:      paper.Alpha(0.88),
		ink:        t.Text,
		muted:      t.TextMuted,
		line:       t.Border,
		accentSoft: accent.Mix(t.Text, 0.25),
	}
}

// fumeQuantize 把视口尺寸按 12 DIP 收档，避免拖动窗口时每帧重排整首歌。
func fumeQuantize(v float32) float32 {
	if v <= 0 {
		return v
	}
	q := float32(int(v/12)) * 12
	if q < 12 {
		q = 12
	}
	return q
}

// npFumePane 画「浮名」皮肤。
func (s *Shell) npFumePane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, _ ui.Color) {
	s.ensureLyrics()
	t := c.Theme()
	pal := fumePaletteFor(t, accent)
	bodyH := max(float32(320), h-96)
	still := c.Preferences().ReduceMotion || s.motionLevel != motionFull
	playing := s.npPlaying()

	root := ui.Box(c).Fill().Clip()
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		root.Draw(func(p *ui.Painter, r ui.Rect) {
			fumePaintBase(p, r, pal, accent)
		})
		root.Children(func() {
			s.fumeHeader(c, pos, nil, pal, accent, w)
			fumeEmptyState(c, pal, s.lyricsState, s.lyricsErr)
		})
		return
	}

	st := &s.npFume
	key := fumeLayoutKey{
		song: s.nowPlaying.ID, doc: s.lyricDoc,
		w: fumeQuantize(w), h: fumeQuantize(bodyH),
		font: appFontFamily, themeSize: t.FontSize,
		offset: s.lyricOffset, gen: s.lyricsGen,
	}
	if !st.ok || st.key != key {
		songChanged := st.ok && st.key.song != key.song
		measure := func(text string, size, width float32, weight int) float32 {
			_, th := c.MeasureText(width, ui.Span{Text: text, Size: size, Weight: weight, Font: appFontFamily})
			return th
		}
		st.article = fumeBuildArticle(s.lyricDoc.Lines, key.w, key.h, measure, s.nowPlaying.ID)
		st.backdrop = fumeBuildBackdrop(st.article.Width, st.article.Height, st.article.Paper, s.nowPlaying.ID)
		if songChanged {
			// 换歌时镜头从新文章中间重新出发，不沿用上一首的位置。
			st.cam = fumeCameraState{}
		}
		st.key, st.ok = key, true
	}
	if len(st.article.Blocks) == 0 {
		// 文档存在但全是空行：与没有歌词一样显示空态，而不是一张空白纸。
		root.Draw(func(p *ui.Painter, r ui.Rect) {
			fumePaintBase(p, r, pal, accent)
		})
		root.Children(func() {
			s.fumeHeader(c, pos, nil, pal, accent, w)
			fumeEmptyState(c, pal, stateEmpty, s.lyricsErr)
		})
		return
	}

	cur := s.lyricIndexAt(pos)
	target := fumeCameraTargetFor(&st.article, cur, pos, w, bodyH)
	now := c.Now()
	dt := float32(1.0 / 60.0)
	if !st.cam.Last.IsZero() {
		if d := now.Sub(st.cam.Last).Seconds(); d > 0 && d < 0.5 {
			dt = float32(d)
		}
	}
	moving := fumeStepCamera(&st.cam, target, dt, still)
	st.cam.Last = now

	// 播放时的呼吸漂浮只作用于绘制副本，不改缓存里的镜头目标。
	drawCam := st.cam
	if playing && !still && drawCam.Scale > 0.01 {
		phase := float64(now.UnixMilli()) / 1000
		drawCam.X += float32(math.Sin(phase*0.42+0.7)) * 5 / drawCam.Scale
		drawCam.Y += float32(math.Sin(phase*0.57+1.3)) * 4 / drawCam.Scale
	}

	root.Draw(func(p *ui.Painter, r ui.Rect) {
		fumePaintBase(p, r, pal, accent)
		fumePaintBackdrop(p, r, &st.backdrop, &drawCam, pal, pos, still)
		s.fumePaintArticle(p, r, &st.article, &drawCam, cur, pos, pal, accent)
	})
	root.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			// 只有按在文章命中区域（正文、避开页眉/页脚控件）才接管，
			// 否则页脚的播放/暂停与进度条永远收不到按下。主键=0，副键不抢。
			if ev.Button != 0 || ev.Y < 52 || ev.Y > bodyH-110 {
				return false
			}
			return fumeHitTest(&st.article, drawCam.target(), cur, w, bodyH, ev.X, ev.Y) >= 0
		case ui.InputPointerUp:
			if ev.Button != 0 {
				return false
			}
			if ev.Canceled {
				return true
			}
			if ev.Y < 52 || ev.Y > bodyH-110 {
				return true
			}
			src := fumeHitTest(&st.article, drawCam.target(), cur, w, bodyH, ev.X, ev.Y)
			if src < 0 || s.player == nil {
				return true
			}
			if bi, ok := st.article.BySource[src]; ok {
				s.player.Seek(st.article.Blocks[bi].Line.At)
				s.npLyricHold = time.Time{}
			}
			return true
		}
		return false
	})
	root.Children(func() {
		s.fumeHeader(c, pos, &st.article, pal, accent, w)
		if !s.npCalm {
			s.fumeFooter(c, pos, accent, pal)
		}
	})
	s.fumeSchedule(c, pos, cur, moving, playing, still)
}

// fumeHeader 是左上角的封面/歌名与右上角的样式名、页码。
func (s *Shell) fumeHeader(c *ui.Context, pos time.Duration, article *fumeArticle, pal fumePalette, accent ui.Color, w float32) {
	song := s.nowPlaying
	total := 0
	if article != nil {
		total = len(article.Blocks)
	}
	ui.Row(c).Absolute().Left(24).Right(24).Top(12).Height(36).Gap(10).
		AlignItems(ui.Center).PassThrough().Children(func() {
		ui.Box(c).Size(30, 30).Radius(MediaRadius).Children(func() {
			s.coverElem(c, song.CoverURL, 30, 30, CoverMedia)
		})
		ui.Column(c).Gap(1).Children(func() {
			ui.Text(c, songTitle(song)).FontSize(13).FontWeight(700).
				TextColor(pal.ink.Alpha(0.88)).SingleLine().MaxWidth(max(float32(140), w*0.32))
			if artists := joinArtists(song.Artists); artists != "" {
				ui.Text(c, artists).FontSize(10.5).TextColor(pal.muted.Alpha(0.9)).SingleLine().
					MaxWidth(max(float32(140), w*0.32))
			}
		})
		ui.Spacer(c).Grow(1)
		if total > 0 {
			cur := s.lyricIndexAt(pos)
			pageIndex := 0
			if article.Rank[cur] > 0 {
				pageIndex = article.Rank[cur] - 1
			} else if cur >= 0 {
				pageIndex = min(cur, total-1)
			}
			page := fumePageLabel(pageIndex, total)
			if page != "" {
				ui.Text(c, page).FontSize(10).FontWeight(600).LetterSpacing(0.8).
					TextColor(pal.muted.Alpha(0.75)).SingleLine()
				ui.Box(c).Width(20).Height(1).Background(pal.line.Alpha(0.8)).PassThrough()
			}
			if article.Limited {
				ui.Text(c, fmt.Sprintf("仅显示前 %d 行", fumeMaxArticleLines)).
					FontSize(9).FontWeight(500).TextColor(pal.muted.Alpha(0.62)).SingleLine()
			}
		}
		ui.Text(c, s.tr(npRhythmLabel("fume"))).FontSize(11).FontWeight(700).LetterSpacing(1).
			TextColor(pal.ink.Alpha(0.55)).SingleLine()
		ui.Text(c, "FUME").FontSize(9.5).FontWeight(600).LetterSpacing(1.6).
			TextColor(accent.Alpha(0.55)).SingleLine()
	})
}

// fumeFooter 是底部进度与播放控件（与其它皮肤同一套）。纸面若是浅色，
// 传入主题墨色而不是固定白，保证控件可读。
func (s *Shell) fumeFooter(c *ui.Context, pos time.Duration, accent ui.Color, pal fumePalette) {
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 96, 14, 96).Gap(4).
		PassThrough().Children(func() {
		s.npScrub(c, pos, accent, pal.ink)
		s.npTransport(c, pal.ink)
	})
}

// fumeEmptyState 是空歌词/加载/错误三态；错误态优先显示上层给出的简要原因。
func fumeEmptyState(c *ui.Context, pal fumePalette, state searchState, errText string) {
	msg, hint := "暂无歌词", "播放一首带歌词的歌曲，歌词会排成一篇文章"
	switch state {
	case stateLoading:
		msg, hint = "歌词加载中…", "稍等，正在取回这一首的歌词"
	case stateError:
		msg = "歌词加载失败"
		hint = ""
		if strings.TrimSpace(errText) != "" {
			msg = strings.TrimSpace(errText)
		}
	case stateUnavailable:
		msg = "未接入歌词服务"
	}
	ui.Column(c).Fill().Center().Gap(8).Children(func() {
		ui.Text(c, "浮名").FontSize(86).FontWeight(800).TextColor(pal.ink.Alpha(0.055)).SingleLine()
		ui.Text(c, msg).FontSize(BodySize).TextColor(pal.ink.Alpha(0.45)).
			TextAlign(ui.Center).Wrap().MaxWidth(520)
		if hint != "" {
			ui.Text(c, hint).FontSize(CaptionSize).TextColor(pal.muted.Alpha(0.72)).
				TextAlign(ui.Center).Wrap().MaxWidth(420)
		}
	})
}

// fumeSchedule 安排下一帧：播放时保持约 25fps 让镜头/背景缓慢动；暂停时
// 只在镜头还没落位时继续；减少动态时只等下一句。
func (s *Shell) fumeSchedule(c *ui.Context, pos time.Duration, cur int, moving, playing, still bool) {
	if playing && !still {
		c.After(40 * time.Millisecond)
		return
	}
	if moving && !still {
		c.After(33 * time.Millisecond)
		return
	}
	if playing && s.lyricDoc != nil && cur >= 0 && cur+1 < len(s.lyricDoc.Lines) {
		if wait := s.lyricDoc.Lines[cur+1].At - pos; wait > 0 {
			c.After(min(wait+20*time.Millisecond, 400*time.Millisecond))
		}
	}
}

// fumePaintBase 画整页的底色渐变与两团柔光。所有颜色来自主题。
func fumePaintBase(p *ui.Painter, r ui.Rect, pal fumePalette, accent ui.Color) {
	if r.W <= 1 || r.H <= 1 {
		return
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 158, Stops: []ui.GradientStop{
		{Color: pal.base.Mix(accent, 0.17), At: 0},
		{Color: pal.base, At: 0.58},
		{Color: pal.base.Mix(ui.Hex("#000000"), 0.16), At: 1},
	}}, 0)
	p.FillRadialGradient(ui.Rect{X: r.X - r.W*0.22, Y: r.Y - r.H*0.30, W: r.W * 0.92, H: r.H * 0.92},
		ui.RadialGradient{Center: ui.Point{X: 0.38, Y: 0.34}, Stops: []ui.GradientStop{
			{Color: pal.accentSoft.Alpha(0.16), At: 0},
			{Color: pal.accentSoft.Alpha(0), At: 1},
		}}, 0)
	p.FillRadialGradient(ui.Rect{X: r.X + r.W*0.35, Y: r.Y + r.H*0.42, W: r.W * 0.80, H: r.H * 0.78},
		ui.RadialGradient{Center: ui.Point{X: 0.5, Y: 0.5}, Stops: []ui.GradientStop{
			{Color: pal.ink.Alpha(0.045), At: 0},
			{Color: pal.ink.Alpha(0), At: 1},
		}}, 0)
}

// fumePaintBackdrop 画几何背景；背景镜头比文章镜头更慢更钝，形成景深。
func fumePaintBackdrop(p *ui.Painter, r ui.Rect, scene *fumeBackdrop, cam *fumeCameraState, pal fumePalette, pos time.Duration, still bool) {
	if scene == nil || len(scene.Shapes) == 0 || cam.Scale <= 0 {
		return
	}
	scale := max(cam.Scale*0.94, 0.2)
	bgX := scene.Width/2 + (cam.X-scene.Width/2)*0.58
	bgY := scene.Height/2 + (cam.Y-scene.Height/2)*0.50
	t := ui.Scaling(scale, scale).Then(ui.Translation(
		r.X+r.W/2-bgX*scale,
		r.Y+r.H/2-bgY*scale,
	))
	p.Transform(t, 0, 0, func() {
		for i := range scene.Shapes {
			sh := &scene.Shapes[i]
			rot := sh.Rotation
			if !still {
				rot += float32(pos.Seconds()) * sh.Speed
			}
			fumePaintShape(p, sh, rot, pal)
		}
	})
}

// fumePaintShape 画一枚几何线框（环 / 方 / 十字 / 星）。
func fumePaintShape(p *ui.Painter, sh *fumeBackdropShape, rotation float32, pal fumePalette) {
	col := pal.muted
	if sh.Accent {
		col = pal.accentSoft
	}
	col = col.Alpha(sh.Opacity)
	width := max(float32(1), sh.Size*0.006)
	half := sh.Size / 2
	p.Transform(ui.Rotation(rotation), sh.X, sh.Y, func() {
		switch sh.Kind {
		case 0:
			p.Stroke(ui.Rect{X: sh.X - half, Y: sh.Y - half, W: sh.Size, H: sh.Size}, col, half, width)
		case 1:
			p.Stroke(ui.Rect{X: sh.X - half, Y: sh.Y - half, W: sh.Size, H: sh.Size}, col, 3, width)
		case 2:
			p.Line(sh.X-half, sh.Y, sh.X+half, sh.Y, width, col)
			p.Line(sh.X, sh.Y-half, sh.X, sh.Y+half, width, col)
		default:
			p.Line(sh.X, sh.Y-half, sh.X+half*0.22, sh.Y, width, col)
			p.Line(sh.X+half*0.22, sh.Y, sh.X, sh.Y+half, width, col)
			p.Line(sh.X, sh.Y+half, sh.X-half*0.22, sh.Y, width, col)
			p.Line(sh.X-half*0.22, sh.Y, sh.X, sh.Y-half, width, col)
		}
	})
}

// fumePaintArticle 画纸张、焦点光晕与所有可见字块。
func (s *Shell) fumePaintArticle(p *ui.Painter, r ui.Rect, article *fumeArticle, cam *fumeCameraState,
	cur int, pos time.Duration, pal fumePalette, accent ui.Color) {
	if article == nil || len(article.Blocks) == 0 || cam.Scale <= 0 {
		return
	}
	scale := max(cam.Scale, 0.2)
	t := ui.Scaling(scale, scale).Then(ui.Translation(
		r.X+r.W/2-cam.X*scale,
		r.Y+r.H/2-cam.Y*scale,
	))
	active, hasActive := article.BySource[cur]

	p.Transform(t, 0, 0, func() {
		// 纸张：略亮的整块底板，边缘一条细线。
		paper := ui.Rect{
			X: article.Paper.Left, Y: article.Paper.Top,
			W: article.Paper.Right - article.Paper.Left,
			H: article.Paper.Bottom - article.Paper.Top,
		}
		p.Fill(paper, pal.paper.Alpha(0.38), 28)
		p.Stroke(paper, pal.line.Alpha(0.55), 28, 1)

		// 当前块背后一团柔和的主色光。
		if hasActive {
			b := &article.Blocks[active]
			rad := max(b.W, b.H) * 0.62
			cx, cy := b.X+b.W/2, b.Y+b.H/2
			p.FillRadialGradient(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2},
				ui.RadialGradient{Center: ui.Point{X: 0.5, Y: 0.5}, Stops: []ui.GradientStop{
					{Color: accent.Alpha(0.14), At: 0},
					{Color: accent.Alpha(0), At: 1},
				}}, 0)
		}

		for _, bi := range article.Order {
			if hasActive && bi == active {
				continue
			}
			b := &article.Blocks[bi]
			if !fumeBlockVisible(b, cam.target(), r.W, r.H) {
				continue
			}
			s.fumePaintBlock(p, b, cur, pos, pal, accent, cam.target(), r.W, r.H, true)
		}
		if hasActive {
			b := &article.Blocks[active]
			if fumeBlockVisible(b, cam.target(), r.W, r.H) {
				// 当前块再放大一点，像从文章里抽出来的一张卡片；上限按
				// 视口四边到块中心的距离计算，保证卡片完整可见。镜头过渡
				// 中间帧里若块本体还没完全进视口，只画文字不画抽卡底板。
				extra := fumeActiveBlockExtra(b, cam.target(), r.W, r.H)
				card := fumeActiveCardFits(b, cam.target(), r.W, r.H)
				cx, cy := b.X+b.W/2, b.Y+b.H/2
				p.Transform(ui.Scaling(extra, extra), cx, cy, func() {
					s.fumePaintBlock(p, b, cur, pos, pal, accent, cam.target(), r.W, r.H, card)
				})
			}
		}
	})
}

// fumePaintBlock 画一块歌词：hero/当前块有纸卡与描边，正文块直接落在纸上；
// 当前句按逐字进度着色，译文/音译始终作为次要行保留。
func (s *Shell) fumePaintBlock(p *ui.Painter, b *fumeBlock, cur int, pos time.Duration, pal fumePalette, accent ui.Color,
	cam fumeCameraTarget, viewW, viewH float32, drawCard bool) {
	alpha := fumeBlockAlpha(b.Source, cur)
	if b.Source == cur {
		alpha *= fumeActiveAlpha(b, pos)
	} else {
		alpha *= fumeEdgeFade(b, cam, viewW, viewH)
	}
	if alpha <= 0.01 {
		return
	}
	rect := ui.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}
	radius := float32(CardRadius)
	if b.Hero {
		radius = 18
	}
	switch {
	case b.Source == cur && drawCard:
		p.Shadow(rect, radius, 0, 16, 40, 0, pal.accentSoft.Alpha(0.16*alpha))
		p.Fill(rect, pal.paper.Alpha(0.90), radius)
		p.Stroke(rect, pal.accentSoft.Alpha(0.30*alpha), radius, 1)
	case b.Hero && drawCard:
		p.Fill(rect, pal.paper.Alpha(0.30*alpha), radius)
		p.Stroke(rect, pal.line.Alpha(0.50*alpha), radius, 1)
	}
	innerW := max(b.W-2*b.PadX, 1)
	p.RichText(b.X+b.PadX, b.Y+b.PadY, innerW, s.fumeSpansFor(b, cur, pos, pal, accent, alpha)...)
	y := b.Y + b.PadY + b.TextH
	if b.TransH > 0 {
		y += max(float32(4), b.Font*0.16)
		col := pal.muted.Alpha(alpha * 0.95)
		if b.Source == cur {
			col = pal.accentSoft.Mix(pal.ink, 0.35).Alpha(max(alpha*0.90, 0.55))
		}
		p.RichText(b.X+b.PadX, y, innerW, ui.Span{
			Text: b.Line.Translation, Font: appFontFamily,
			Size: b.TransFont, Weight: 500, Color: col,
		})
		y += b.TransH
	}
	if b.RomanH > 0 {
		y += 3
		col := pal.muted.Alpha(alpha * 0.72)
		p.RichText(b.X+b.PadX, y, innerW, ui.Span{
			Text: b.Line.Romanization, Font: appFontFamily,
			Size: b.RomanFont, Weight: 500, Color: col,
		})
	}
}

// fumeBlockAlpha 按离当前句的远近淡化字块；过去句比未来句稍亮，像已被
// 读过的文章段落。
func fumeBlockAlpha(source, cur int) float32 {
	if source == cur {
		return 1
	}
	d := source - cur
	if d < 0 {
		d = -d
	}
	if source < cur {
		switch {
		case d <= 2:
			return 0.55
		case d <= 4:
			return 0.32
		default:
			return 0.18
		}
	}
	switch {
	case d <= 2:
		return 0.42
	case d <= 4:
		return 0.24
	default:
		return 0.14
	}
}

// fumeEdgeFade 把靠近页眉/页脚的上下文块淡出，避免镜头扫过的大字顶到
// 歌名和进度条上；当前块在视口中部，不受影响。
func fumeEdgeFade(b *fumeBlock, cam fumeCameraTarget, w, h float32) float32 {
	scale := max(cam.Scale, 0.001)
	sy := h/2 + (b.Y+b.H/2-cam.Y)*scale
	fade := float32(1)
	if top := clamp01((sy - 56) / 78); top < fade {
		fade = top
	}
	if bottom := clamp01((h - 40 - sy) / 96); bottom < fade {
		fade = bottom
	}
	return fade
}

// fumeActiveAlpha 让当前句在刚开唱时从半透明浮现，避免硬切；减少动态
// 时直接全亮，避免没有逐帧刷新却停在半透明。
func fumeActiveAlpha(b *fumeBlock, pos time.Duration) float32 {
	if !motionEnabled {
		return 1
	}
	since := pos - b.Line.At
	if since < 0 {
		return 0.5
	}
	if since < 420*time.Millisecond {
		return 0.5 + 0.5*float32(since)/float32(420*time.Millisecond)
	}
	return 1
}

// fumeSpansFor 复用 fumeState.spans，给当前句拆「已唱/未唱」两段，其它块
// 整块一个 span。每次调用立即交给 RichText，缓冲可安全复用。
func (s *Shell) fumeSpansFor(b *fumeBlock, cur int, pos time.Duration, pal fumePalette, accent ui.Color, alpha float32) []ui.Span {
	st := &s.npFume
	st.spans = st.spans[:0]
	weight := 500
	if b.Hero {
		weight = 800
	}
	if b.Source != cur {
		st.spans = append(st.spans, ui.Span{
			Text: b.Line.Text, Font: appFontFamily, Size: b.Font,
			Weight: weight, Color: pal.ink.Alpha(alpha * 0.90),
		})
		return st.spans
	}
	if len(b.Line.Words) > 0 {
		sung, _ := lyricLineSpans(b.Line, pos)
		runes := []rune(b.Line.Text)
		n := min(utf8.RuneCountInString(sung), len(runes))
		if n > 0 {
			st.spans = append(st.spans, ui.Span{
				Text: string(runes[:n]), Font: appFontFamily, Size: b.Font,
				Weight: 800, Color: accent.Mix(pal.ink, 0.35).Alpha(alpha),
			})
		}
		if n < len(runes) {
			st.spans = append(st.spans, ui.Span{
				Text: string(runes[n:]), Font: appFontFamily, Size: b.Font,
				Weight: 800, Color: pal.ink.Alpha(alpha),
			})
		}
		return st.spans
	}
	st.spans = append(st.spans, ui.Span{
		Text: b.Line.Text, Font: appFontFamily, Size: b.Font,
		Weight: 700, Color: pal.ink.Alpha(alpha),
	})
	return st.spans
}

// fumePageLabel 是页眉的「当前句 / 总数」。
func fumePageLabel(index, total int) string {
	if total <= 0 || index < 0 {
		return ""
	}
	return fmt.Sprintf("%02d / %02d", index+1, total)
}
