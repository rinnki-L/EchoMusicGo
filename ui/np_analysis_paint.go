package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/player"
)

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
