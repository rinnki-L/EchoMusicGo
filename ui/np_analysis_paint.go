package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/player"
)

// ---- 绘制 ----

// anCard 画磨砂卡片：半透明白底、顶部渐亮、细边与投影。
func anCard(p *ui.Painter, r ui.Rect, scale float32) {
	rad := 34 * scale
	w := ui.Hex("#ffffff")
	p.Shadow(r, rad, 0, 18*scale, 48*scale, 0, ui.RGBA(0, 0, 0, 0.22))
	p.Fill(r, w.Alpha(0.085), rad)
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: w.Alpha(0.07), At: 0}, {Color: w.Alpha(0), At: 0.5},
	}}, rad)
	p.Stroke(r, w.Alpha(0.14), rad, 1)
}

// record 画唱片：转速缓起缓停、标签是旋转的封面、固定高光。
func (v *npAnalysisView) record(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, playing bool, scale float32) {
	now := p.Now()
	if now != v.recAt {
		dt := float32(now.Sub(v.recAt).Seconds())
		if v.recAt.IsZero() || dt > 0.25 {
			dt = 1.0 / 60
		}
		v.recAt = now
		to := float32(0)
		if playing {
			to = 1
		}
		// 约半秒起转、稍久收转，像唱盘的重量。
		k := 1 - npExpf(-dt*6)
		if to < v.spin {
			k = 1 - npExpf(-dt*3.5)
		}
		v.spin += (to - v.spin) * k
		if npAbs32(to-v.spin) < 0.002 {
			v.spin = to
		}
		// 全速约 1.8 秒一圈（33⅓ 转）。
		v.turn = math.Mod(v.turn+float64(dt*200*v.spin), 360)
	}
	if v.spin > 0.002 {
		p.AnimationFrameRate(60)
	}
	white := ui.Hex("#ffffff")
	R := r.W / 2
	cx, cy := r.X+R, r.Y+R
	p.Shadow(r, R, 0, R*0.04, R*0.12, 0, ui.RGBA(0, 0, 0, 0.45))
	p.Fill(r, ui.RGB(16, 16, 18), R)
	for i := 0; i < 14; i++ {
		rr := R * (0.42 + 0.56*float32(i)/14)
		g := ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}
		p.Stroke(g, white.Alpha(0.035+0.02*float32(i%3)), rr, 1)
	}
	// 固定高光：唱片在下面转，光泽不动。
	p.FillConicGradient(r, ui.ConicGradient{Angle: 30, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.08), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.06), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, R)
	lr := R * 0.36
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	if bmp == nil {
		p.Fill(label, white.Alpha(0.3), lr)
	} else {
		p.Transform(ui.Rotation(float32(v.turn)), cx, cy, func() {
			p.Clip(label, lr, func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	hole := R * 0.035
	p.Fill(ui.Rect{X: cx - hole, Y: cy - hole, W: 2 * hole, H: 2 * hole}, ui.RGB(12, 12, 14), hole)
}

// anDraw 画下卡的全部读数，坐标与参考构图一致。
func (s *Shell) anDraw(p *ui.Painter, r ui.Rect, scale, W float32, accent ui.Color) {
	v := &s.an
	_, rc, lw := anCols(W)
	white := ui.Hex("#ffffff")
	S := func(x float32) float32 { return x * scale }
	small := func(size float32) float32 { return max(size*anFloor(scale), S(size)) }
	label := func(x, y float32, t string) {
		p.RichText(r.X+S(x), r.Y+S(y), S(400), ui.Span{Text: t, Size: small(12.5), Weight: 700,
			LetterSpacing: S(1.5), Color: white.Alpha(0.6)})
	}
	right := func(x, y float32, t string, size float32, weight int, color ui.Color, spacing float32) {
		sp := ui.Span{Text: t, Size: size, Weight: weight, Color: color, LetterSpacing: spacing, Features: "tnum"}
		tw, _ := p.MeasureText(S(600), sp)
		p.RichText(r.X+S(x)-tw, r.Y+S(y), S(600), sp)
	}
	note := func(x, y float32, t string) { right(x, y, t, small(11.5), 600, white.Alpha(0.5), S(1)) }
	tiny := func(x, y float32, t string, align float32) {
		sp := ui.Span{Text: t, Size: small(10), Weight: 600, Color: white.Alpha(0.42), Features: "tnum"}
		tw, _ := p.MeasureText(S(200), sp)
		p.RichText(x-tw*align, y, S(200), sp)
	}
	lr := anLX + lw

	// 立体声频谱。
	label(anLX, 32, "立体声频谱")
	note(lr, 34, "左 ▲ · 右 ▼")
	sp := ui.Rect{X: r.X + S(anLX), Y: r.Y + S(62), W: S(lw), H: S(112)}
	mid := sp.Y + sp.H/2
	slot := sp.W / player.AnBands
	bw := max(float32(1), slot*0.56)
	cap := max(float32(1), S(2))
	maxH := sp.H/2 - cap - 1
	p.Fill(ui.Rect{X: sp.X, Y: mid, W: sp.W, H: 1}, white.Alpha(0.2), 0)
	shape := func(x float32) float32 { return float32(math.Pow(float64(clamp01(x)), 1.3)) }
	for i := 0; i < player.AnBands; i++ {
		x := sp.X + float32(i)*slot + (slot-bw)/2
		l, rr := shape(v.l[i]), shape(v.r[i])
		hl, hr := max(float32(1), l*maxH), max(float32(1), rr*maxH)
		p.Fill(ui.Rect{X: x, Y: mid - hl, W: bw, H: hl}, white.Alpha(0.3+0.6*l), 0)
		p.Fill(ui.Rect{X: x, Y: mid + 1, W: bw, H: hr}, white.Alpha(0.2+0.5*rr), 0)
		if pl := shape(v.pkL[i]) * maxH; pl > 2 {
			p.Fill(ui.Rect{X: x, Y: mid - pl - cap - 1, W: bw, H: cap}, accent, 0)
		}
		if pr := shape(v.pkR[i]) * maxH; pr > 2 {
			p.Fill(ui.Rect{X: x, Y: mid + 2 + pr, W: bw, H: cap}, accent.Alpha(0.75), 0)
		}
	}
	if v.peakBand >= 0 {
		p.Fill(ui.Rect{X: sp.X + float32(v.peakBand)*slot, Y: sp.Y - S(6),
			W: max(float32(2), slot), H: max(float32(2), S(2))}, accent, 0)
	}
	for _, f := range anTicks {
		x := sp.X + sp.W*anPitch(f.hz)
		p.Fill(ui.Rect{X: x, Y: sp.Y + sp.H + S(2), W: 1, H: S(4)}, white.Alpha(0.3), 0)
		tiny(x, sp.Y+sp.H+S(7), f.name, 0.5)
	}

	// 频谱瀑布：从环形历史直接按列画（低音在下、高音在上）。
	label(anLX, 210, "频谱瀑布")
	note(lr, 212, "近 6 秒")
	gr := ui.Rect{X: r.X + S(anLX), Y: r.Y + S(234), W: S(lw), H: S(50)}
	npGram(p, gr, v, accent)
	for _, f := range anTicks {
		if f.hz != 100 && f.hz != 1000 && f.hz != 10000 {
			continue
		}
		y := gr.Y + gr.H*(1-anPitch(f.hz))
		p.Fill(ui.Rect{X: gr.X + gr.W - S(4), Y: y, W: S(4), H: 1}, white.Alpha(0.35), 0)
		tiny(gr.X+gr.W-S(7), y-small(10)*0.65, f.name, 1)
	}

	// 响度：近 30 秒短期曲线 + 已测平均虚线。
	label(anLX, 300, "响度")
	loudNote := "短期 LUFS · 近 30 秒"
	if v.songOK {
		loudNote += fmt.Sprintf(" · 已测 %.1f", v.songLUFS)
	}
	note(lr, 302, loudNote)
	lg := ui.Rect{X: r.X + S(anLX), Y: r.Y + S(324), W: S(lw), H: S(68)}
	p.Fill(lg, white.Alpha(0.04), S(8))
	pad := lg.H * 0.08
	yOf := func(lv float32) float32 { return lg.Y + pad + (1-lv)*(lg.H-2*pad) }
	for _, l := range []float64{-10, -20} {
		y := yOf(npLufsShown(l))
		p.Fill(ui.Rect{X: lg.X + S(26), Y: y, W: lg.W - S(26), H: 1}, white.Alpha(0.07), 0)
		tiny(lg.X+S(6), y-small(10)*0.65, fmt.Sprint(l), 0)
	}
	if v.loudN >= 2 {
		n := len(v.loud)
		step := lg.W / float32(n-1)
		var line, area ui.Path
		x0 := lg.X + float32(n-v.loudN)*step
		var sum float32
		for i := 0; i < v.loudN; i++ {
			lv := v.loud[(v.loudI-v.loudN+i+2*n)%n]
			sum += lv
			x, y := x0+float32(i)*step, yOf(lv)
			if i == 0 {
				line.MoveTo(x, y)
				area.MoveTo(x, lg.Y+lg.H)
			}
			line.LineTo(x, y)
			area.LineTo(x, y)
		}
		area.LineTo(lg.X+lg.W, lg.Y+lg.H).Close()
		p.Clip(lg, S(8), func() {
			p.FillPath(&area, white.Alpha(0.12))
			p.StrokePath(&line, max(float32(1), S(1.4)), white.Alpha(0.85))
		})
		mean := sum / float32(v.loudN)
		if v.songOK {
			mean = npLufsShown(v.songLUFS)
		}
		ay := yOf(mean)
		for dx := float32(0); dx < lg.W; dx += S(8) {
			p.Fill(ui.Rect{X: lg.X + dx, Y: ay, W: S(4), H: 1}, accent, 0)
		}
	}

	// 速度与调性。
	label(rc, 32, "速度")
	dot := S(8)
	p.Fill(ui.Rect{X: r.X + S(rc+44), Y: r.Y + S(36), W: dot, H: dot}, accent.Alpha(v.beatAlpha()), dot/2)
	measuring := ui.Span{Text: "测量中", Size: small(16), Weight: 500, Color: white.Alpha(0.5)}
	if v.bpm > 0 {
		bp := ui.Span{Text: fmt.Sprint(int(v.bpm + 0.5)), Size: S(40), Weight: 300, Color: white, Features: "tnum"}
		bw, _ := p.MeasureText(S(300), bp)
		p.RichText(r.X+S(rc), r.Y+S(52), S(300), bp)
		p.RichText(r.X+S(rc)+bw+S(6), r.Y+S(76), S(80), ui.Span{Text: "BPM", Size: small(11.5),
			Weight: 600, Color: white.Alpha(0.5), LetterSpacing: S(1)})
	} else {
		p.RichText(r.X+S(rc), r.Y+S(66), S(300), measuring)
	}
	kx := rc + 165
	label(kx, 32, "调性")
	if v.key != "" {
		p.RichText(r.X+S(kx), r.Y+S(56), S(200), ui.Span{Text: v.key, Size: S(30), Weight: 400, Color: white})
		sure := "把握低"
		switch {
		case v.keySure > 0.12:
			sure = "把握高"
		case v.keySure > 0.05:
			sure = "把握中"
		}
		note(W-41, 34, sure)
	} else {
		p.RichText(r.X+S(kx), r.Y+S(66), S(200), measuring)
	}

	// 四路电平：左/右/平衡/宽度。
	meter := func(y float32, name string, fill, at, hold float32) {
		label(rc, y-10, name)
		bar := ui.Rect{X: r.X + S(rc+65), Y: r.Y + S(y), W: S(W - 41 - rc - 65), H: max(float32(2), S(4))}
		p.Fill(bar, white.Alpha(0.14), bar.H/2)
		if fill >= 0 {
			p.Fill(ui.Rect{X: bar.X, Y: bar.Y, W: bar.W * clamp01(fill), H: bar.H}, white.Alpha(0.85), bar.H/2)
		}
		if hold > 0.01 {
			p.Fill(ui.Rect{X: bar.X + bar.W*clamp01(hold)*0.99, Y: bar.Y - S(3),
				W: max(float32(1), S(2)), H: bar.H + S(6)}, accent, 0)
		}
		if at >= 0 {
			d := S(10)
			p.Fill(ui.Rect{X: bar.X + bar.W*at - d/2, Y: bar.Y + bar.H/2 - d/2, W: d, H: d}, accent, d/2)
		}
		if name == "平衡" {
			p.Fill(ui.Rect{X: bar.X + bar.W/2, Y: bar.Y - S(3), W: 1, H: bar.H + S(6)}, white.Alpha(0.35), 0)
		}
	}
	for i, m := range anMeterHints {
		y := float32(anMeterY + anMeterGap*i)
		switch i {
		case 0:
			meter(y, m.name, v.lvL, -1, v.holdL)
		case 1:
			meter(y, m.name, v.lvR, -1, v.holdR)
		case 2:
			meter(y, m.name, -1, 0.5+max(-1, min(1, v.bal*2.5))*0.46, 0)
		case 3:
			meter(y, m.name, v.wid, -1, 0)
		}
	}

	// 十二项读数，三行四列。
	vals := s.anReadings()
	for i, rd := range anReadHints {
		col, row := i%4, i/4
		x := rc + anReadX[col]
		y := float32(anReadY + anReadGap*row)
		val := vals[i]
		p.RichText(r.X+S(x), r.Y+S(y), S(120), ui.Span{Text: val, Size: S(22), Weight: 500,
			Color: white, Features: "tnum"})
		if i == anReadPeak && v.peak >= npFullPeak && p.Now().Sub(v.clipAt) < 2*time.Second {
			vw, _ := p.MeasureText(S(120), ui.Span{Text: val, Size: S(22), Weight: 500, Features: "tnum"})
			d := S(7)
			p.Fill(ui.Rect{X: r.X + S(x) + vw + S(4), Y: r.Y + S(y+4), W: d, H: d},
				ui.Hex("#ff453a"), d/2)
		}
		p.RichText(r.X+S(x), r.Y+S(y+28), S(120), ui.Span{Text: rd.name, Size: small(11.5),
			Weight: 600, Color: white.Alpha(0.55)})
	}

	// 暂停：全部定格、灰化，并打出胶囊。
	if k := v.paused; k > 0.01 {
		p.Fill(r, ui.RGBA(18, 18, 22, 0.42*k), S(34))
		pill := ui.Span{Text: "已暂停", Size: small(12.5), Weight: 700,
			Color: white.Alpha(0.9 * k), LetterSpacing: S(1)}
		pw, ph := p.MeasureText(S(200), pill)
		b := ui.Rect{X: r.X + r.W/2 - pw/2 - S(12), Y: r.Y + S(14), W: pw + S(24), H: ph + S(8)}
		p.Fill(b, white.Alpha(0.14*k), b.H/2)
		p.RichText(b.X+S(12), b.Y+S(4), S(200), pill)
	}
}

// npGram 把环形历史画成瀑布：最旧在左、最新在右，低音在下、高音在上。
func npGram(p *ui.Painter, gr ui.Rect, v *npAnalysisView, accent ui.Color) {
	white := ui.Hex("#ffffff")
	p.Fill(gr, white.Alpha(0.04), 8)
	cols := min(v.gramN, npAnPx)
	if cols == 0 {
		return
	}
	cw := gr.W / npAnPx
	x0 := gr.X + gr.W - float32(cols)*cw
	bh := gr.H / float32(player.AnBands)
	p.Clip(gr, 8, func() {
		for c := 0; c < cols; c++ {
			col := &v.gram[(v.gramN-cols+c)%npAnPx]
			x := x0 + float32(c)*cw
			for b := 0; b < player.AnBands; b++ {
				lv := float32(col[b]) / 255
				if lv < 0.02 {
					continue
				}
				y := gr.Y + gr.H*(1-float32(b+1)/float32(player.AnBands))
				p.Fill(ui.Rect{X: x, Y: y, W: cw + 0.5, H: bh + 0.5},
					accent.Mix(white, lv).Alpha(min(1, lv*1.2)), 0)
			}
		}
	})
}

// npMiniSpectrum 画进度下的小频谱：安静处一个点，响处一根柱。
func npMiniSpectrum(p *ui.Painter, r ui.Rect, v *npAnalysisView, scale float32) {
	const n = 56
	slot := r.W / n
	dot := 2.4 * scale
	for i := 0; i < n; i++ {
		b := i * player.AnBands / n
		lv := (v.l[b] + v.r[b]) / 2
		lv = clamp01(lv * lv * 1.6)
		x := r.X + float32(i)*slot + (slot-dot)/2
		h := max(dot, r.H*lv)
		p.Fill(ui.Rect{X: x, Y: r.Y + r.H - h, W: dot, H: h},
			ui.Hex("#ffffff").Alpha(0.45+0.45*lv), dot/2)
	}
}
