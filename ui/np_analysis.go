package ui

// 分析页（Cloudy ui_analysis.go 的移植，AGPL-3.0）：封面/唱片 + 正在播放卡、
// 双声道频谱、频谱瀑布、响度（LUFS）、峰值与削波、BPM、调性、音源信息、
// 当前歌词。分析只在停在本页时开启（只在本页 SetAnalyzing），暂停时定格。

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/player"
)

// npAnalyzer 是分析页需要的播放器读法；*player.Player 天然满足。
type npAnalyzer interface {
	Playing() bool
	Position() time.Duration
	Duration() time.Duration
	Analysis() (player.Analysis, bool)
	AnalysisLows(dst []float32) (int, float64)
	AnalysisBandHz(b int) float32
	AnalysisLoudness() (float64, float64, bool)
	AnalysisPeak(seconds float64) float32
	AnalysisChroma() ([12]float32, float64)
	SourceFormat() (rate, bits int)
}

const (
	npAnPx      = 220 // 瀑布画布宽
	npLoudSlots = 300 // 响度环
	npLowsSlots = 420 // 低频环
	npFullPeak  = 0.999
)

// npAnalysisView 是分析页的缓动/历史状态（跨帧保留）。
type npAnalysisView struct {
	stepped time.Time

	l, r, pkL, pkR [player.AnBands]float32
	lvL, lvR       float32
	holdL, holdR   float32
	holdLAt        time.Time
	holdRAt        time.Time
	bal, wid       float32
	low, mid, high float32
	bright         float32
	corr           float32
	peakBand       int
	peakHz         float32
	live           bool
	liveAt         time.Time

	loud         [npLoudSlots]float32
	loudN, loudI int
	loudAt       time.Time

	readAt         time.Time
	lufsM, lufsS   float64
	lufsOK         bool
	peak, peakSong float32
	clips          int
	clipAt         time.Time
	key            string
	keySure        float32
	of             string
	paused         float32

	lows    [npLowsSlots]float32
	bpmHist []float32
	bpm     float32
	tempoAt time.Time
	beat    float32
	beatAt  time.Time
	flux    float32
	lastLow float32

	gram   [2]*ui.Canvas
	front  int
	gramAt time.Time
}

func npExpf(x float32) float32 { return float32(math.Exp(float64(x))) }
func npAbs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

// step 把分析状态推进到 now（每帧一次）。
func (v *npAnalysisView) step(now time.Time, pl npAnalyzer, songID string) {
	if now == v.stepped {
		return
	}
	dt := float32(now.Sub(v.stepped).Seconds())
	if v.stepped.IsZero() || dt > 0.25 {
		dt = 1.0 / 60
	}
	v.stepped = now
	playing := pl.Playing()
	pk := 1 - npExpf(-dt*8)
	if playing {
		v.paused -= v.paused * pk
	} else {
		v.paused += (1 - v.paused) * pk
	}
	v.beat = max(0, v.beat-dt*4)
	if songID != v.of {
		v.of = songID
		v.peakSong, v.clips, v.key, v.keySure = 0, 0, "", 0
		v.readAt = time.Time{}
	}
	if !playing {
		return // 暂停：定格
	}
	an, ok := pl.Analysis()
	if ok {
		v.live, v.liveAt = true, now
	} else if now.Sub(v.liveAt) > 400*time.Millisecond {
		v.live = false
	}
	up, down := 1-npExpf(-dt*24), 1-npExpf(-dt*7)
	ease := func(x *float32, to float32) {
		k := down
		if to > *x {
			k = up
		}
		*x += (to - *x) * k
	}
	var sumL, sumR, diff, wsum, top float32
	var low, mid, high float32
	topI := -1
	for i := 0; i < player.AnBands; i++ {
		var a, b float32
		if ok {
			a, b = an.L[i], an.R[i]
		}
		ease(&v.l[i], a)
		ease(&v.r[i], b)
		v.pkL[i] = max(v.l[i], v.pkL[i]-dt*0.35)
		v.pkR[i] = max(v.r[i], v.pkR[i]-dt*0.35)
		sumL += v.l[i]
		sumR += v.r[i]
		diff += npAbs32(v.l[i] - v.r[i])
		mono := (v.l[i] + v.r[i]) / 2
		if mono > top {
			top, topI = mono, i
		}
		wsum += mono * float32(i)
		switch {
		case i < 12:
			low += mono
		case i < 36:
			mid += mono
		default:
			high += mono
		}
	}
	level := func(rms float32) float32 {
		if rms <= 0 {
			return 0
		}
		return clamp01((20*float32(math.Log10(float64(rms))) + 54) / 60)
	}
	var tl, tr float32
	if ok {
		tl, tr = level(an.RmsL), level(an.RmsR)
	}
	ease(&v.lvL, tl)
	ease(&v.lvR, tr)
	hold := func(lv float32, h *float32, at *time.Time) {
		if lv >= *h {
			*h, *at = lv, now
		} else if now.Sub(*at) > 900*time.Millisecond {
			*h = max(lv, *h-dt*0.5)
		}
	}
	hold(v.lvL, &v.holdL, &v.holdLAt)
	hold(v.lvR, &v.holdR, &v.holdRAt)
	s := 1 - npExpf(-dt*6)
	tot := sumL + sumR
	bal, wid, bright := float32(0), float32(0), float32(0)
	if tot > 0.05 {
		bal = (sumR - sumL) / tot
		wid = clamp01(diff / tot * 2.5)
		bright = clamp01(wsum / (tot / 2) / 40)
	}
	v.bal += (bal - v.bal) * s
	v.wid += (wid - v.wid) * s
	v.bright += (bright - v.bright) * s
	v.low += (clamp01(low/12*1.25) - v.low) * s
	v.mid += (clamp01(mid/24*1.4) - v.mid) * s
	v.high += (clamp01(high/28*1.7) - v.high) * s
	corr := float32(0)
	if ok {
		corr = an.Corr
	}
	v.corr += (corr - v.corr) * s
	v.peakBand = -1
	if top > 0.04 {
		v.peakBand = topI
		v.peakHz = pl.AnalysisBandHz(topI)
	}
	if ok {
		rise := max(0, an.Low-v.lastLow)
		v.lastLow = an.Low
		v.flux += (rise - v.flux) * 0.05
		if rise > v.flux*1.8+0.03 && now.Sub(v.beatAt) > 220*time.Millisecond {
			v.beat, v.beatAt = 1, now
		}
	}
	if now.Sub(v.readAt) >= 200*time.Millisecond {
		v.readAt = now
		v.lufsM, v.lufsS, v.lufsOK = pl.AnalysisLoudness()
		v.peak = pl.AnalysisPeak(0.3)
		v.peakSong = max(v.peakSong, v.peak)
		if v.peak >= npFullPeak && now.Sub(v.clipAt) > 500*time.Millisecond {
			v.clips++
			v.clipAt = now
		}
		if ch, secs := pl.AnalysisChroma(); secs >= 8 {
			v.key, v.keySure = player.KeyOf(ch)
		}
	}
	if now.Sub(v.loudAt) >= 100*time.Millisecond {
		v.loudAt = now
		shown := (v.lvL + v.lvR) / 2
		if v.lufsOK {
			shown = npLufsShown(v.lufsS)
		}
		v.loud[v.loudI] = shown
		v.loudI = (v.loudI + 1) % len(v.loud)
		v.loudN = min(v.loudN+1, len(v.loud))
	}
	if now.Sub(v.tempoAt) >= time.Second {
		v.tempoAt = now
		n, per := pl.AnalysisLows(v.lows[:])
		if bpm, ok := player.TempoOf(v.lows[len(v.lows)-n:], per); ok {
			v.bpmHist = append(v.bpmHist, bpm)
			if len(v.bpmHist) > 7 {
				v.bpmHist = v.bpmHist[1:]
			}
			sorted := slices.Clone(v.bpmHist)
			slices.Sort(sorted)
			v.bpm = sorted[len(sorted)/2]
		} else if !v.live && now.Sub(v.liveAt) > 20*time.Second {
			v.bpmHist, v.bpm = v.bpmHist[:0], 0
		}
	}
}

// moving 报告分析页是否还需要续帧。
func (v *npAnalysisView) moving(playing bool) bool {
	return playing || v.beat > 0 || v.paused < 0.995
}

func npLufsShown(lufs float64) float32 { return clamp01(float32((lufs + 30) / 26)) }

// npAnalysisPane 画分析页。
func (s *Shell) npAnalysisPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	pl, ok := s.npAnalyzer()
	if !ok {
		cloudyEmpty(c, "未接入播放器分析")
		return
	}
	now := c.Now()
	v := &s.an
	playing := pl.Playing()
	v.step(now, pl, s.nowPlaying.ID)
	// 停在本页才测；离开已由 nowPlayingView 关掉。
	if v.moving(playing) {
		c.After(16 * time.Millisecond)
	}
	padX := max(float32(40), w*0.05)
	ui.Column(c).FillWidth().FillHeight().Padding(8, padX, 20, padX).Gap(14).Children(func() {
		ui.Row(c).FillWidth().Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
			// 左卡：封面/唱片 + 正在播放 + 控件 + 进度 + 小频谱。
			ui.Column(c).Width(min(w*0.42, 520)).Gap(10).Children(func() {
				s.npAnCover(c, accent, v, pl, white)
				ui.Text(c, songTitle(s.nowPlaying)).FontSize(26).FontWeight(800).SingleLine()
				ui.Text(c, joinArtists(s.nowPlaying.Artists)).FontSize(15).TextColor(white.Alpha(0.7)).SingleLine()
				ui.Text(c, anSourceLabel(pl)).FontSize(12).TextColor(white.Alpha(0.55)).SingleLine()
				s.npTransport(c, white)
				s.npScrub(c, pos, accent, white)
				// 小频谱。
				ui.Box(c).FillWidth().Height(36).Draw(func(p *ui.Painter, r ui.Rect) {
					npMiniSpectrum(p, r, v, 1)
				})
			})
			// 右卡：频谱 / 瀑布 / 响度 / BPM / 调性 / 电平 / 读数。
			ui.Box(c).Grow(1).Basis(0).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					s.npAnSection(c, "立体声频谱", "左 ▲ · 右 ▼", 130, func(p *ui.Painter, r ui.Rect) {
						npStereo(p, r, v, accent)
					})
					s.npAnSection(c, "频谱瀑布", "近 6 秒", 70, func(p *ui.Painter, r ui.Rect) {
						npGram(p, r, v, accent)
					})
					s.npAnSection(c, "响度", "短期 LUFS · 近 30 秒", 74, func(p *ui.Painter, r ui.Rect) {
						npLoudness(p, r, v, accent)
					})
					ui.Row(c).FillWidth().Gap(24).Children(func() {
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, "速度").FontSize(11).FontWeight(700).TextColor(white.Alpha(0.6))
							if v.bpm > 0 {
								ui.Text(c, fmt.Sprintf("%d BPM", int(v.bpm+0.5))).FontSize(28).FontWeight(300).TextColor(white)
							} else {
								ui.Text(c, "测量中").FontSize(16).TextColor(white.Alpha(0.5))
							}
						})
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, "调性").FontSize(11).FontWeight(700).TextColor(white.Alpha(0.6))
							if v.key != "" {
								ui.Text(c, v.key).FontSize(22).FontWeight(400).TextColor(white)
							} else {
								ui.Text(c, "测量中").FontSize(16).TextColor(white.Alpha(0.5))
							}
						})
						ui.Column(c).Gap(4).Grow(1).Children(func() {
							npMeter(c, "左", v.lvL, v.holdL, white)
							npMeter(c, "右", v.lvR, v.holdR, white)
						})
					})
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						npReading(c, "短期响度", lufsVal(v.lufsS, v.lufsOK), white)
						npReading(c, "峰值 dB", peakVal(v.peak), white)
						npReading(c, "削波", fmt.Sprint(v.clips), white)
						npReading(c, "BPM", fmt.Sprintf("%d", int(v.bpm+0.5)), white)
					})
				})
			})
		})
		// 当前歌词。
		s.npAnLyric(c, pos, white)
	})
	// 暂停定格遮罩。
	if v.paused > 0.02 {
		ui.Box(c).Absolute().Left(0).Top(0).FillWidth().Height(h).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, ui.RGBA(18, 18, 22, 0.28*v.paused), 0)
		})
	}
}

// npAnCover 画封面与半出唱片。
func (s *Shell) npAnCover(c *ui.Context, accent ui.Color, v *npAnalysisView, pl npAnalyzer, white ui.Color) {
	size := float32(200)
	ui.Box(c).Width(size + 150).Height(size).Children(func() {
		// 唱片（半出封面右侧）。
		ui.Box(c).Absolute().Left(size*0.62).Top(0).Size(size*0.92, size*0.92).
			Draw(func(p *ui.Painter, r ui.Rect) {
				npRecord(p, r, accent, pl.Playing())
			})
		// 封面。
		ui.Box(c).Absolute().Left(0).Top(0).Children(func() {
			s.coverElem(c, s.nowPlaying.CoverURL, size, size, CoverCard)
		})
	})
}

// npAnSection 画带标题的分析小节。
func (s *Shell) npAnSection(c *ui.Context, title, note string, height float32, draw func(*ui.Painter, ui.Rect)) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, title).FontSize(11).FontWeight(700).LetterSpacing(1.2).TextColor(t.TextMuted)
			ui.Spacer(c).Grow(1)
			ui.Text(c, note).FontSize(10).TextColor(t.TextMuted)
		})
		ui.Box(c).FillWidth().Height(height).Draw(draw)
	})
}

// npAnLyric 画当前歌词。
func (s *Shell) npAnLyric(c *ui.Context, pos time.Duration, white ui.Color) {
	text := ""
	if s.lyricDoc != nil {
		if i := s.lyricIndexAt(pos); i >= 0 && i < len(s.lyricDoc.Lines) {
			text = s.convertText(s.lyricDoc.Lines[i].Text)
		}
	}
	if text == "" {
		return
	}
	ui.Text(c, text).FontSize(26).FontWeight(800).TextColor(white).SingleLine().TextAlign(ui.Center)
}

// npMeter 画一条电平条。
func npMeter(c *ui.Context, name string, fill, hold float32, white ui.Color) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).FontSize(10).TextColor(t.TextMuted).Width(24)
		ui.Box(c).Grow(1).Height(4).Radius(2).Background(white.Alpha(0.14)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * clamp01(fill), H: r.H}, white.Alpha(0.85), r.H/2)
				if hold > 0.01 {
					p.Fill(ui.Rect{X: r.X + r.W*clamp01(hold)*0.99, Y: r.Y - 2, W: 2, H: r.H + 4}, t.Accent, 0)
				}
			})
	})
}

// npReading 画一格读数。
func npReading(c *ui.Context, name, value string, white ui.Color) {
	t := c.Theme()
	ui.Column(c).Gap(1).Children(func() {
		ui.Text(c, value).FontSize(18).FontWeight(500).TextColor(white)
		ui.Text(c, name).FontSize(10).TextColor(t.TextMuted)
	})
}

func lufsVal(v float64, ok bool) string {
	if !ok {
		return "--"
	}
	return fmt.Sprintf("%.1f", v)
}
func peakVal(p float32) string {
	if p <= 0 {
		return "--"
	}
	return fmt.Sprintf("%.1f", min(0, 20*math.Log10(float64(p))))
}

// anSourceLabel 是音源信息一行。
func anSourceLabel(pl npAnalyzer) string {
	rate, bits := pl.SourceFormat()
	kind := "在线音源"
	parts := []string{kind}
	if rate > 0 {
		if bits > 0 {
			parts = append(parts, fmt.Sprintf("%.1f kHz · %d bit", float64(rate)/1000, bits))
		} else {
			parts = append(parts, fmt.Sprintf("%.1f kHz", float64(rate)/1000))
		}
	}
	if d := pl.Duration().Seconds(); d > 1 {
		parts = append(parts, fmt.Sprintf("%d:%02d", int(d)/60, int(d)%60))
	}
	out := parts[0]
	for _, p := range parts[1:] {
		out += " · " + p
	}
	return out
}

// ---- 绘制 ----

// npRecord 画唱片（黑胶 + 封面标签）。
func npRecord(p *ui.Painter, r ui.Rect, accent ui.Color, playing bool) {
	R := r.W / 2
	cx, cy := r.X+R, r.Y+R
	p.Shadow(r, R, 0, R*0.04, R*0.12, 0, ui.RGBA(0, 0, 0, 0.4))
	p.Fill(r, ui.RGB(16, 16, 18), R)
	for i := 0; i < 12; i++ {
		rr := R * (0.44 + 0.54*float32(i)/12)
		p.Stroke(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, ui.Hex("#ffffff").Alpha(0.04), rr, 1)
	}
	lr := R * 0.36
	p.Fill(ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}, accent.Mix(ui.Hex("#ffffff"), 0.35), lr)
	hole := R * 0.035
	p.Fill(ui.Rect{X: cx - hole, Y: cy - hole, W: 2 * hole, H: 2 * hole}, ui.RGB(12, 12, 14), hole)
}

// npStereo 画双声道频谱。
func npStereo(p *ui.Painter, r ui.Rect, v *npAnalysisView, accent ui.Color) {
	mid := r.Y + r.H/2
	slot := r.W / player.AnBands
	bw := max(float32(1), slot*0.56)
	cap := float32(2)
	maxH := r.H/2 - cap - 1
	p.Fill(ui.Rect{X: r.X, Y: mid, W: r.W, H: 1}, ui.Hex("#ffffff").Alpha(0.2), 0)
	shape := func(x float32) float32 { return float32(math.Pow(float64(clamp01(x)), 1.3)) }
	for i := 0; i < player.AnBands; i++ {
		x := r.X + float32(i)*slot + (slot-bw)/2
		l, rr := shape(v.l[i]), shape(v.r[i])
		hl, hr := max(float32(1), l*maxH), max(float32(1), rr*maxH)
		p.Fill(ui.Rect{X: x, Y: mid - hl, W: bw, H: hl}, ui.Hex("#ffffff").Alpha(0.3+0.6*l), 0)
		p.Fill(ui.Rect{X: x, Y: mid + 1, W: bw, H: hr}, ui.Hex("#ffffff").Alpha(0.2+0.5*rr), 0)
		if pl := shape(v.pkL[i]) * maxH; pl > 2 {
			p.Fill(ui.Rect{X: x, Y: mid - pl - cap - 1, W: bw, H: cap}, accent, 0)
		}
		if pr := shape(v.pkR[i]) * maxH; pr > 2 {
			p.Fill(ui.Rect{X: x, Y: mid + 2 + pr, W: bw, H: cap}, accent.Alpha(0.75), 0)
		}
	}
}

// npGram 画频谱瀑布。
func npGram(p *ui.Painter, r ui.Rect, v *npAnalysisView, accent ui.Color) {
	if v.gram[0] == nil {
		v.gram[0], v.gram[1] = ui.NewCanvas(npAnPx, player.AnBands), ui.NewCanvas(npAnPx, player.AnBands)
	}
	now := p.Now()
	if now.Sub(v.gramAt) >= 28*time.Millisecond && (v.live || v.lvL+v.lvR > 0.01) {
		v.gramAt = now
		back, front := v.gram[1-v.front], v.gram[v.front]
		back.Draw(p, func(cp *ui.Painter) {
			cp.ImageRegion(front.Bitmap(), ui.Rect{X: 1, W: npAnPx - 1, H: player.AnBands},
				ui.Rect{W: npAnPx - 1, H: player.AnBands}, ui.ImageOptions{})
			for y := 0; y < player.AnBands; y++ {
				b := player.AnBands - 1 - y
				lv := float32(math.Pow(float64(clamp01((v.l[b]+v.r[b])/2)), 1.8))
				if lv < 0.02 {
					continue
				}
				cp.Fill(ui.Rect{X: npAnPx - 1, Y: float32(y), W: 1, H: 1}, accent.Mix(ui.Hex("#ffffff"), lv).Alpha(min(1, lv*1.2)), 0)
			}
		})
		v.front = 1 - v.front
	}
	p.Fill(r, ui.Hex("#ffffff").Alpha(0.04), 8)
	if g := v.gram[v.front]; g != nil {
		p.Clip(r, 8, func() { p.ImageRegion(g.Bitmap(), ui.Rect{}, r, ui.ImageOptions{}) })
	}
}

// npLoudness 画响度曲线。
func npLoudness(p *ui.Painter, r ui.Rect, v *npAnalysisView, accent ui.Color) {
	p.Fill(r, ui.Hex("#ffffff").Alpha(0.04), 8)
	pad := r.H * 0.08
	yOf := func(lv float32) float32 { return r.Y + pad + (1-lv)*(r.H-2*pad) }
	for _, l := range []float64{-10, -20} {
		y := yOf(npLufsShown(l))
		p.Fill(ui.Rect{X: r.X + 26, Y: y, W: r.W - 26, H: 1}, ui.Hex("#ffffff").Alpha(0.07), 0)
	}
	if v.loudN < 2 {
		return
	}
	n := len(v.loud)
	step := r.W / float32(n-1)
	var line, area ui.Path
	x0 := r.X + float32(n-v.loudN)*step
	for i := 0; i < v.loudN; i++ {
		lv := v.loud[(v.loudI-v.loudN+i+2*n)%n]
		x, y := x0+float32(i)*step, yOf(lv)
		if i == 0 {
			line.MoveTo(x, y)
			area.MoveTo(x, r.Y+r.H)
		}
		line.LineTo(x, y)
		area.LineTo(x, y)
	}
	area.LineTo(r.X+r.W, r.Y+r.H).Close()
	p.Clip(r, 8, func() {
		p.FillPath(&area, ui.Hex("#ffffff").Alpha(0.12))
		p.StrokePath(&line, max(float32(1), 1.4), ui.Hex("#ffffff").Alpha(0.85))
	})
}

// npMiniSpectrum 画小频谱。
func npMiniSpectrum(p *ui.Painter, r ui.Rect, v *npAnalysisView, s float32) {
	const n = 56
	slot := r.W / n
	dot := 2.4 * s
	for i := 0; i < n; i++ {
		b := i * player.AnBands / n
		lv := (v.l[b] + v.r[b]) / 2
		lv = clamp01(lv * lv * 1.6)
		x := r.X + float32(i)*slot + (slot-dot)/2
		h := max(dot, r.H*lv)
		p.Fill(ui.Rect{X: x, Y: r.Y + r.H - h, W: dot, H: h}, ui.Hex("#ffffff").Alpha(0.45+0.45*lv), dot/2)
	}
}
