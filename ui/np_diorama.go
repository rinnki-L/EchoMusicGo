package ui

// 镜台播放页皮肤：3D 点云空间 + 镜头缓行 + 空间中的歌词字块。
//
// 高配简化版：粒子/基元是确定性的 Go 点集，按 dioProject 做 2.5D 透视；
// 当前句字号最大、最亮，前后句沿弧线后退并淡出。粒子画在半分辨率 Canvas
// （30/20/15/8 fps 四档），文字每帧按投影重画以保持清晰；几何、粒子与文本
// 测量都缓存，每帧只更新投影。无 Three.js/Pixi、无 cgo、无新增依赖。

import (
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
)

type dioDioramaState struct {
	started        time.Time
	song           string
	seed           uint64
	q              dioQuality
	scene          dioScene
	canvas         *ui.Canvas
	canvasW        int
	canvasH        int
	lastCanvas     time.Time
	widths         dioTextCache
	planes         []dioTextPlane
	planeOrder     []dioTextPlane
	formationOrder []int
	hover          int
}

// release 释放换肤后不再需要的 Canvas 与布局数据；布景缓存保留，切回镜台
// 可以直接复用。
func (st *dioDioramaState) release() {
	st.canvas = nil
	st.canvasW, st.canvasH = 0, 0
	st.lastCanvas = time.Time{}
	st.planes = nil
	clear(st.planeOrder)
	st.planeOrder = st.planeOrder[:0]
	st.formationOrder = st.formationOrder[:0]
	st.widths.clear()
	st.hover = -1
}

func (st *dioDioramaState) reset(song string, seed uint64, q dioQuality) {
	st.song = song
	st.seed = seed
	st.q = q
	st.scene = dioBuildScene(seed, q)
	st.canvas = nil
	st.canvasW, st.canvasH = 0, 0
	st.lastCanvas = time.Time{}
	st.widths.clear()
	st.planes = nil
	st.planeOrder = st.planeOrder[:0]
	st.formationOrder = st.formationOrder[:0]
	st.hover = -1
	st.started = time.Time{}
}

func (s *Shell) npDioramaPlayhead(fallback time.Duration) time.Duration {
	if s.player != nil {
		return s.player.Position()
	}
	return fallback
}

func (st *dioDioramaState) measure(p *ui.Painter, text string, size float32, weight int) (float32, float32) {
	return st.widths.measure(func(t string, s float32, w int) (float32, float32) {
		return p.MeasureText(0, ui.Span{Text: t, Size: s, Weight: w})
	}, text, size, weight)
}

// npDioramaPane 画镜台皮肤。
func (s *Shell) npDioramaPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	pos = s.npDioramaPlayhead(pos)
	q := dioQualityFor(w, h, c.Preferences().ReduceMotion, s.motionLevel)
	st := &s.npDiorama
	seed := dioSongSeed(s.nowPlaying.ID, s.lyricDoc)
	if st.song != s.nowPlaying.ID || st.seed != seed {
		st.reset(s.nowPlaying.ID, seed, q)
	} else if st.q != q {
		st.q = q
		st.scene = dioBuildScene(seed, q)
		st.formationOrder = st.formationOrder[:0]
		st.canvas = nil
		st.canvasW, st.canvasH = 0, 0
		st.lastCanvas = time.Time{}
	}

	area := ui.Box(c.Key("np-diorama")).Fill().Clip()
	area.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputPointerMove:
			hit := dioHitLine(st.planes, ev.X, ev.Y)
			if hit != st.hover {
				st.hover = hit
				c.After(16 * time.Millisecond) // 暂停时也要重画悬停高亮
			}
			return false
		case ev.Kind == ui.InputPointerDown && ev.Button == 0:
			// 先认领按下，抬起才会回到同一元素；空白处不拦截。
			return dioHitLine(st.planes, ev.X, ev.Y) >= 0
		case ev.Kind == ui.InputPointerUp && ev.Button == 0 && !ev.Canceled:
			hit := dioHitLine(st.planes, ev.X, ev.Y)
			if hit >= 0 && s.lyricDoc != nil && hit < len(s.lyricDoc.Lines) {
				if s.player != nil {
					s.player.Seek(s.lyricDoc.Lines[hit].At)
				}
				return true
			}
		}
		return false
	})
	area.Draw(func(p *ui.Painter, r ui.Rect) {
		s.dioPaint(p, r, pos, accent, white, q)
	})

	// 顶部小标题与当前歌名。
	ui.Row(c).Absolute().Left(24).Right(24).Top(16).Height(30).Gap(10).
		AlignItems(ui.Center).PassThrough().Children(func() {
		ui.Text(c, npRhythmLabel("diorama")).FontSize(12).FontWeight(700).TextColor(accent.Mix(white, 0.55).Alpha(0.85))
		ui.Text(c, songTitle(s.nowPlaying)).FontSize(14).FontWeight(700).
			TextColor(white).SingleLine().Shrink(1).MinWidth(0)
		if artists := joinArtists(s.nowPlaying.Artists); artists != "" {
			ui.Text(c, artists).FontSize(12).TextColor(white.Alpha(0.48)).SingleLine()
		}
	})
	// 底部进度与控件（与其它整页皮肤一致）。
	if !s.npCalm {
		ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 96, 16, 96).Gap(6).
			PassThrough().Children(func() {
			s.npScrub(c, pos, accent, white)
			s.npTransport(c, white)
		})
	}
}

func (s *Shell) dioPaint(p *ui.Painter, r ui.Rect, fallbackPos time.Duration, accent, white ui.Color, q dioQuality) {
	st := &s.npDiorama
	now := p.Now()
	if st.started.IsZero() {
		st.started = now
	}
	pos := s.npDioramaPlayhead(fallbackPos)
	cur := -1
	frac := float32(0)
	if s.lyricDoc != nil && dioHasText(s.lyricDoc.Lines) {
		cur = s.lyricIndexAt(pos)
		frac = dioLineFrac(s.lyricDoc.Lines, cur, pos)
	}
	t := float32(now.Sub(st.started).Seconds())
	if t < 0 {
		t = 0
	}
	progress := float32(max(cur, 0)) + frac
	cam := dioCameraAt(progress, t, st.seed)
	travel := float32(pos.Seconds()) * dioTravelPerSecond

	cw, ch := max(1, int(r.W/2)), max(1, int(r.H/2))
	if st.canvas == nil || st.canvasW != cw || st.canvasH != ch {
		st.canvas = ui.NewCanvas(cw, ch)
		st.canvasW, st.canvasH = cw, ch
		st.lastCanvas = time.Time{}
	}
	frame := time.Second / time.Duration(max(1, q.FPS))
	if st.lastCanvas.IsZero() || now.Sub(st.lastCanvas) >= frame {
		st.lastCanvas = now
		st.canvas.Draw(p, func(cp *ui.Painter) {
			s.dioPaintWorld(cp, ui.Rect{W: float32(cw), H: float32(ch)}, cam, t, travel, accent, white, q)
		})
	}
	p.ImageRegion(st.canvas.Bitmap(), ui.Rect{}, r, ui.ImageOptions{})

	if s.lyricDoc != nil && dioHasText(s.lyricDoc.Lines) {
		planes := dioLayoutText(s.lyricDoc.Lines, cur, frac, r.W, r.H, st.seed, q, cam,
			func(text string, size float32, weight int) (float32, float32) {
				return st.measure(p, text, size, weight)
			})
		st.planes = planes
		ordered := st.planeOrder[:0]
		ordered = append(ordered, planes...)
		sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Depth > ordered[j].Depth })
		st.planeOrder = ordered
		dioPaintText(p, r.X, r.Y, ordered, cur, accent, white, st.hover)
	} else {
		st.planes = nil
		sp := ui.Span{Text: "暂无歌词", Size: max(16, min(30, r.W*0.032)), Weight: 600,
			Color: white.Alpha(0.42)}
		tw, th := p.MeasureText(0, sp)
		p.RichText(r.X+(r.W-tw)/2, r.Y+r.H*0.46-th/2, 0, sp)
	}
	if s.npPlaying() {
		p.AnimationFrameRate(float32(max(1, q.FPS)))
	}
}

// dioPaintWorld 画点云布景（在低分辨率 Canvas 里）。所有粒子的世界坐标固定，
// travel 把 z 循环成「从远处流向镜头」的窗口；相机横移/俯仰再叠在上面。
func (s *Shell) dioPaintWorld(p *ui.Painter, r ui.Rect, cam dioCamera, t, travel float32,
	accent, white ui.Color, q dioQuality) {
	// 颜色全部从主题 token 派生：accent（封面/主题强调色）、white 与其暗部渐变。
	top, foot := npFallbackGradient(accent)
	dark := ui.RGBA(0, 0, 0, 1)
	top = top.Mix(dark, 0.42)
	foot = foot.Mix(dark, 0.58)
	p.FillGradient(r, ui.LinearGradient{Angle: 160, Stops: []ui.GradientStop{
		{Color: top, At: 0}, {Color: foot, At: 1},
	}}, 0)
	halo := accent.Mix(white, 0.3)
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.5, Y: 0.46},
		Radius: max(r.W, r.H) * 0.78,
		Stops: []ui.GradientStop{
			{Color: halo.Alpha(0.13), At: 0},
			{Color: halo.Alpha(0.035), At: 0.45},
			{Color: halo.Alpha(0), At: 1},
		},
	}, 0)

	horizon := r.H * 0.86
	// 镜台地面：一条极淡的地平线与下半部的反光渐层。
	p.FillGradient(ui.Rect{X: r.X, Y: horizon, W: r.W, H: r.H - horizon}, ui.LinearGradient{
		Angle: 180, Stops: []ui.GradientStop{
			{Color: accent.Alpha(0), At: 0},
			{Color: accent.Alpha(0.10), At: 1},
		},
	}, 0)
	p.Fill(ui.Rect{X: r.X, Y: horizon, W: r.W, H: 1}, accent.Alpha(0.14), 0)

	// 点云按当前深度从远到近画，重叠关系稳定；order 复用，避免每帧分配。
	scene := &s.npDiorama.scene
	st := &s.npDiorama
	order := st.formationOrder[:0]
	for i := range scene.Formations {
		order = append(order, i)
	}
	sort.SliceStable(order, func(i, j int) bool {
		a := scene.Formations[order[i]]
		b := scene.Formations[order[j]]
		return dioWrapTravel(a.Center.Z, travel, dioSceneDepth, dioSceneDustNear) >
			dioWrapTravel(b.Center.Z, travel, dioSceneDepth, dioSceneDustNear)
	})
	st.formationOrder = order
	for _, i := range order {
		dioPaintFormation(p, &scene.Formations[i], cam, r, t, travel, horizon, accent, white, q)
	}
	for _, d := range scene.Dust {
		z := dioWrapTravel(d.Z, travel*1.12, dioSceneDepth, dioSceneDustNear)
		x := d.X + 0.15*float32(math.Sin(float64(t*0.08+d.Phase)))
		y := d.Y + 0.10*float32(math.Sin(float64(t*0.07+d.Phase*1.3)))
		proj := dioProject(cam, dioVec3{X: x, Y: y, Z: z}, r.W, r.H)
		if !proj.Visible {
			continue
		}
		alpha := dioDepthLife(proj.Depth) * (0.30 + 0.20*(0.5+0.5*float32(math.Sin(float64(t*1.1+d.Phase)))))
		dioPaintDot(p, proj.X, proj.Y, dioClampSize(d.Size*proj.Scale*0.9), dioParticleColor(d.ColorSlot, accent, white), alpha)
		if q.Reflect {
			dioPaintReflection(p, proj.X, proj.Y, dioClampSize(d.Size*proj.Scale*0.85), dioParticleColor(d.ColorSlot, accent, white), alpha*0.5, horizon)
		}
	}

	// 底部压暗，控件与字块更可读。
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(0, 0, 0, 0), At: 0.62},
		{Color: ui.RGBA(0, 0, 0, 0.36), At: 1},
	}}, 0)
}

func dioPaintFormation(p *ui.Painter, f *dioFormation, cam dioCamera, r ui.Rect, t, travel, horizon float32,
	accent, white ui.Color, q dioQuality) {
	z := dioWrapTravel(f.Center.Z, travel, dioSceneDepth, dioSceneDustNear)
	x := f.Center.X + 0.28*float32(math.Sin(float64(t*0.11+f.DriftPhase)))
	y := f.Center.Y + 0.16*float32(math.Sin(float64(t*0.09+f.DriftPhase*1.7)))
	angle := t*f.Spin + f.DriftPhase
	for _, pt := range f.Points {
		lx := pt.X * f.Radius
		ly := pt.Y * f.Radius * f.StretchY
		lz := pt.Z * f.Radius
		wx, wz := dioRotateY(lx, lz, angle)
		proj := dioProject(cam, dioVec3{X: x + wx, Y: y + ly, Z: z + wz}, r.W, r.H)
		if !proj.Visible {
			continue
		}
		alpha := dioDepthLife(proj.Depth) * (0.66 + 0.34*(0.5+0.5*float32(math.Sin(float64(t*1.55+pt.Phase)))))
		size := dioClampSize(pt.Size * (0.7 + 0.5*f.Radius) * proj.Scale)
		col := dioParticleColor(f.ColorSlot^pt.ColorSlot, accent, white)
		dioPaintDot(p, proj.X, proj.Y, size, col, alpha)
		if size >= 2.2 {
			dioPaintDot(p, proj.X, proj.Y, size*2.2, col, alpha*0.10)
		}
		if q.Reflect {
			dioPaintReflection(p, proj.X, proj.Y, size, col, alpha, horizon)
		}
	}
}

func dioPaintDot(p *ui.Painter, x, y, size float32, c ui.Color, alpha float32) {
	if alpha <= 0.01 {
		return
	}
	if size < 1 {
		size = 1
	}
	if size > 7 {
		size = 7
	}
	r := ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}
	p.Fill(r, c.Alpha(dioClamp01(alpha)), size/2)
}

func dioPaintReflection(p *ui.Painter, x, y, size float32, c ui.Color, alpha, horizon float32) {
	if y >= horizon || horizon <= 0 {
		return
	}
	dy := horizon - y
	ry := horizon + dy*0.92
	fade := dioClamp01(1 - dy/max(horizon*0.9, 1))
	if fade <= 0.02 {
		return
	}
	dioPaintDot(p, x, ry, size*0.9, c, alpha*0.22*fade)
}

func dioClampSize(v float32) float32 {
	if v < 1 {
		return 1
	}
	if v > 7 {
		return 7
	}
	return v
}

func dioParticleColor(slot uint8, accent, white ui.Color) ui.Color {
	if slot&1 == 0 {
		return accent.Mix(white, 0.58)
	}
	return white
}

// dioPaintText 把已按深度排好的字块从远到近叠上去；当前句加一层柔光。
func dioPaintText(p *ui.Painter, ox, oy float32, ordered []dioTextPlane, cur int, accent, white ui.Color, hover int) {
	if len(ordered) == 0 {
		return
	}
	// 悬停底先画，避免盖住邻居文字。
	if hover >= 0 {
		for _, pl := range ordered {
			if pl.Line != hover || pl.Active {
				continue
			}
			rr := pl.rect()
			p.Fill(ui.Rect{X: ox + rr.X, Y: oy + rr.Y, W: rr.W, H: rr.H}, white.Alpha(0.055), 8)
		}
	}
	for _, pl := range ordered {
		col := white
		switch pl.Kind {
		case dioTextTranslation, dioTextRomanization:
			col = white.Alpha(0.8)
		default:
			if !pl.Active && cur >= 0 && pl.Line < cur {
				col = accent.Mix(white, 0.62)
			}
		}
		if hover == pl.Line && !pl.Active {
			col = col.Mix(accent, 0.45)
		}
		if pl.Active && pl.Kind == dioTextLyric {
			dioDrawDioPlane(p, ox, oy, pl, accent.Mix(white, 0.35), pl.Opacity*0.22, 1.02)
		}
		if pl.Emphasis {
			// 当前句多行块只在最后一行下沿画一条强调线。
			w := min(pl.W*0.16, 76)
			p.Fill(ui.Rect{X: ox + pl.X - w/2, Y: oy + pl.Y + pl.H/2 + 2, W: w, H: 2},
				accent.Alpha(0.72), 1)
		}
		dioDrawDioPlane(p, ox, oy, pl, col, pl.Opacity, 1)
	}
}

func dioDrawDioPlane(p *ui.Painter, ox, oy float32, pl dioTextPlane, col ui.Color, alpha, scale float32) {
	if alpha <= 0.01 || pl.Text == "" {
		return
	}
	cx, cy := ox+pl.X, oy+pl.Y
	w, h := pl.W*scale, pl.H*scale
	font := pl.Font * scale
	p.Transform(ui.Rotation(pl.Roll), cx, cy, func() {
		p.RichText(cx-w/2, cy-h/2, 0, ui.Span{
			Text: pl.Text, Size: font, Weight: pl.Weight, Color: col.Alpha(dioClamp01(alpha)),
		})
	})
}
