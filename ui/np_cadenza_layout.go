package ui

// 心象（Cadenza）皮肤的纯布局：不碰 ui.Context，只吃测量后的尺寸，
// 输出当前句大字块与前后句碎片块的落点。表驱动单测直接钉住「不越界、
// 不重叠、窄窗退化纵向堆叠」这几条硬约束。

import (
	"math"
	"strings"
)

// cadenzaSize 是一个已经测量好的文本块尺寸（DIP）。
type cadenzaSize struct {
	W, H float32
}

// cadenzaSpot 是一个块的落点；坐标相对歌词区左上角，Rotate 为角度。
type cadenzaSpot struct {
	X, Y, W, H float32
	Rotate     float32
	Visible    bool
}

// cadenzaScatterInput 是拼贴布局的全部输入。
// Frags 按「前句由近到远，再后句由近到远」排列，PrevCount 是前句块数。
type cadenzaScatterInput struct {
	W, H      float32
	Hero      cadenzaSize
	Frags     []cadenzaSize
	PrevCount int
	Seed      float64
	Narrow    bool
}

// cadenzaGap 是块与块之间的最小间距。
const cadenzaGap float32 = 12

// cadenzaScatterPad 是拼贴区域的呼吸边距：窗口很矮时压缩，否则窄窗 16、宽窗 24。
func cadenzaScatterPad(narrow bool, h float32) float32 {
	if !narrow {
		return 24
	}
	if h < 320 {
		return 10
	}
	return 16
}

// cadenzaAnyVisible 报告碎片里是否至少有一块放得下。
func cadenzaAnyVisible(spots []cadenzaSpot) bool {
	for _, s := range spots {
		if s.Visible {
			return true
		}
	}
	return false
}

// cadenzaHaloCenter 返回焦点光圈在窗口绝对坐标里的中心。
// boxX/boxY 是装饰绘制盒的绝对左上角；planX/planY 是它的 body 相对原点；
// hero 落点也是 body 相对并含 area 偏移。直接用 hero 坐标会漏掉 body 的
// 96px 顶栏偏移，光圈会整体上移。
func cadenzaHaloCenter(boxX, boxY, planX, planY float32, hero cadenzaSpot) (float32, float32) {
	return boxX + (hero.X - planX) + hero.W/2,
		boxY + (hero.Y - planY) + hero.H*0.46
}

// 文本测量与实际绘制之间留的余量：不同字体/字号的行高与字宽有少量出入，
// 直接拿 MeasureText 的宽高做卡片尺寸会让最后一行或最后一个字贴边溢出。
const (
	cadenzaTextMeasureSlop float32 = 1.12
	cadenzaTextWidthSlop   float32 = 1.06
)

// cadenzaRand 是由种子决定的稳定伪随机数，保证同一句每次落点一致。
func cadenzaRand(seed, salt float64) float32 {
	x := math.Sin(seed*12.9898+salt*78.233) * 43758.5453
	return float32(x - math.Floor(x))
}

// cadenzaRotatedBounds 返回旋转后块的轴对齐包围盒，用于碰撞检测。
func cadenzaRotatedBounds(s cadenzaSpot) cadenzaSpot {
	rad := float64(s.Rotate) * math.Pi / 180
	c := float32(math.Abs(math.Cos(rad)))
	si := float32(math.Abs(math.Sin(rad)))
	w := s.W*c + s.H*si
	h := s.W*si + s.H*c
	return cadenzaSpot{X: s.X + (s.W-w)/2, Y: s.Y + (s.H-h)/2, W: w, H: h}
}

// cadenzaInside 报告旋转后的块是否完整落在 pad 内缩的区域内。
func cadenzaInside(s cadenzaSpot, pad, w, h float32) bool {
	b := cadenzaRotatedBounds(s)
	return b.X >= pad-0.01 && b.Y >= pad-0.01 &&
		b.X+b.W <= w-pad+0.01 && b.Y+b.H <= h-pad+0.01
}

// cadenzaOverlaps 报告两个块（含旋转包围盒）之间是否小于 gap。
func cadenzaOverlaps(a, b cadenzaSpot, gap float32) bool {
	ra, rb := cadenzaRotatedBounds(a), cadenzaRotatedBounds(b)
	return ra.X-gap < rb.X+rb.W && ra.X+ra.W+gap > rb.X &&
		ra.Y-gap < rb.Y+rb.H && ra.Y+ra.H+gap > rb.Y
}

// cadenzaScatter 摆放当前句与上下文碎片：
//   - 宽窗：当前句居中并做小幅偏置；碎片围绕当前句按椭圆环向外找空位，
//     前句偏左、后句偏右，找不到才退到左右边缘列。
//   - 窄窗：当前句居中，前句向上、后句向下顺序堆叠，全部不旋转。
//
// 返回的 Frags 与输入等长；Visible=false 表示这一块放不下、调用方应跳过。
func cadenzaScatter(in cadenzaScatterInput) (cadenzaSpot, []cadenzaSpot) {
	w, h := max(in.W, 1), max(in.H, 1)
	pad := cadenzaScatterPad(in.Narrow, h)
	hero := cadenzaSpot{
		W:       min(max(in.Hero.W, 1), max(w-2*pad, 1)),
		H:       min(max(in.Hero.H, 1), max(h-2*pad, 1)),
		Visible: true,
	}
	dx, dy := float32(0), float32(0)
	if !in.Narrow {
		dx = (cadenzaRand(in.Seed, 1) - 0.5) * w * 0.08
		dy = (cadenzaRand(in.Seed, 2) - 0.5) * h * 0.05
		hero.Rotate = (cadenzaRand(in.Seed, 3) - 0.5) * 1.6
	}
	hero.X = clampF32((w-hero.W)/2+dx, pad, max(pad, w-pad-hero.W))
	hero.Y = clampF32((h-hero.H)/2+dy, pad, max(pad, h-pad-hero.H))
	hero = cadenzaClampSpot(hero, pad, w, h)

	spots := make([]cadenzaSpot, len(in.Frags))
	if in.Narrow {
		cadenzaStackFrags(in, hero, pad, w, h, spots)
		return hero, spots
	}
	cadenzaRingFrags(in, hero, pad, w, h, spots)
	return hero, spots
}

// cadenzaStackFrags 是窄窗布局：前句从当前块上沿往上排，后句从下沿往下排。
func cadenzaStackFrags(in cadenzaScatterInput, hero cadenzaSpot, pad, w, h float32, spots []cadenzaSpot) {
	prev := min(max(in.PrevCount, 0), len(in.Frags))
	y := hero.Y - cadenzaGap
	for i := 0; i < prev; i++ {
		fw := min(max(in.Frags[i].W, 1), max(w-2*pad, 1))
		fh := min(max(in.Frags[i].H, 1), max(h-2*pad, 1))
		y -= fh
		if y < pad {
			break
		}
		x := clampF32((w-fw)/2+(cadenzaRand(in.Seed, float64(i+1))-0.5)*w*0.05, pad, max(pad, w-pad-fw))
		spots[i] = cadenzaSpot{X: x, Y: y, W: fw, H: fh, Visible: true}
		y -= cadenzaGap
	}
	y = hero.Y + hero.H + cadenzaGap
	for i := prev; i < len(in.Frags); i++ {
		fw := min(max(in.Frags[i].W, 1), max(w-2*pad, 1))
		fh := min(max(in.Frags[i].H, 1), max(h-2*pad, 1))
		if y+fh > h-pad {
			break
		}
		x := clampF32((w-fw)/2+(cadenzaRand(in.Seed, float64(i+1))-0.5)*w*0.05, pad, max(pad, w-pad-fw))
		spots[i] = cadenzaSpot{X: x, Y: y, W: fw, H: fh, Visible: true}
		y += fh + cadenzaGap
	}
}

// cadenzaRingFrags 是宽窗布局：碎片围绕当前块按椭圆环找空位。
func cadenzaRingFrags(in cadenzaScatterInput, hero cadenzaSpot, pad, w, h float32, spots []cadenzaSpot) {
	placed := []cadenzaSpot{hero}
	cx, cy := hero.X+hero.W/2, hero.Y+hero.H/2
	for i := range in.Frags {
		fw := min(max(in.Frags[i].W, 1), max(w-2*pad, 1))
		fh := min(max(in.Frags[i].H, 1), max(h-2*pad, 1))
		base := float64(math.Pi) // 前句偏左
		if i >= in.PrevCount {
			base = 0 // 后句偏右
		}
		found := false
		var spot cadenzaSpot
		for ring := 0; ring < 14 && !found; ring++ {
			rx := hero.W/2 + fw/2 + cadenzaGap + float32(ring)*26
			ry := hero.H/2 + fh/2 + cadenzaGap + float32(ring)*20
			for k := 0; k < 7; k++ {
				jitter := (cadenzaRand(in.Seed+float64(i)*5.13, float64(ring*17+k)) - 0.5) * 1.45
				ang := base + float64(jitter)
				cand := cadenzaSpot{
					X:       cx + float32(math.Cos(ang))*rx - fw/2,
					Y:       cy + float32(math.Sin(ang))*ry - fh/2,
					W:       fw,
					H:       fh,
					Rotate:  (cadenzaRand(in.Seed+float64(i)*2.31, 9) - 0.5) * 6,
					Visible: true,
				}
				if !cadenzaInside(cand, pad, w, h) || cadenzaHits(cand, placed) {
					continue
				}
				spot, found = cand, true
				break
			}
		}
		if !found {
			spot, found = cadenzaEdgeSpot(fw, fh, pad, w, h, placed)
		}
		if found {
			spots[i] = spot
			placed = append(placed, spot)
		}
	}
}

// cadenzaClampSpot 按旋转包围盒把块收进 pad 内缩的区域。
func cadenzaClampSpot(s cadenzaSpot, pad, w, h float32) cadenzaSpot {
	b := cadenzaRotatedBounds(s)
	dx, dy := float32(0), float32(0)
	if b.X < pad {
		dx = pad - b.X
	} else if b.X+b.W > w-pad {
		dx = w - pad - (b.X + b.W)
	}
	if b.Y < pad {
		dy = pad - b.Y
	} else if b.Y+b.H > h-pad {
		dy = h - pad - (b.Y + b.H)
	}
	s.X += dx
	s.Y += dy
	return s
}

// cadenzaHits 报告候选块是否与已落位块重叠。
func cadenzaHits(cand cadenzaSpot, placed []cadenzaSpot) bool {
	for _, other := range placed {
		if cadenzaOverlaps(cand, other, cadenzaGap) {
			return true
		}
	}
	return false
}

// cadenzaEdgeSpot 是环形都放不下时的兜底：沿左右边缘从上往下找空位。
func cadenzaEdgeSpot(fw, fh, pad, w, h float32, placed []cadenzaSpot) (cadenzaSpot, bool) {
	xs := [2]float32{pad, w - pad - fw}
	for _, x := range xs {
		for y := pad; y+fh <= h-pad; y += 16 {
			cand := cadenzaSpot{X: x, Y: y, W: fw, H: fh, Visible: true}
			if !cadenzaHits(cand, placed) {
				return cand, true
			}
		}
	}
	return cadenzaSpot{}, false
}

// cadenzaHash 是缓存键用的轻量 FNV-1a，避免把整段文字塞进 key（不分配）。
func cadenzaHash(text string) uint64 {
	return cadenzaHashInto(uint64(1469598103934665603), text)
}

func cadenzaHashInto(h uint64, text string) uint64 {
	for i := 0; i < len(text); i++ {
		h ^= uint64(text[i])
		h *= 1099511628211
	}
	return h
}

// cadenzaWordsHash 把逐字片段的时间与文本一起纳入缓存键：同长度的字换了、
// 或逐字时间轴改了，都必须重新测量/着色。
func cadenzaWordsHash(words []LyricWord) uint64 {
	h := uint64(1469598103934665603)
	for _, w := range words {
		h = cadenzaHashInto(h, w.Text)
		h ^= uint64(w.At)
		h *= 1099511628211
		h ^= uint64(w.Duration)
		h *= 1099511628211
	}
	return h
}

// cadenzaHeroFont 按可用宽度与字数决定当前句字号：宽窗更大，长句递减，
// 下限 20、上限 TitleSize×1.8，保证长句也能换行而不是溢出。
func cadenzaHeroFont(areaW float32, text string) float32 {
	n := len([]rune(text))
	base := clampF32(areaW*0.062, 24, TitleSize*1.8)
	penalty := float32(0)
	if n > 10 {
		penalty = min(float32(n-10)*0.9, base-20)
	}
	return clampF32(base-penalty, 20, TitleSize*1.8)
}

// cadenzaSplitPhrase 把一句上下文歌词切成最多两段适合做成小字块的话；
// 优先在中间附近的标点/空格断开，单段过长时截断加「…」。
func cadenzaSplitPhrase(text string, maxRunes int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if maxRunes <= 0 {
		maxRunes = 24
	}
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return []string{text}
	}
	mid := len(runes) / 2
	best := -1
	reach := len(runes) / 3
	for d := 0; d <= reach && best < 0; d++ {
		for _, j := range [2]int{mid - d, mid + d} {
			if j > 0 && j < len(runes) && cadenzaBreakRune(runes[j-1]) {
				best = j
				break
			}
		}
	}
	if best < 0 {
		best = mid
	}
	parts := []string{
		strings.TrimSpace(string(runes[:best])),
		strings.TrimSpace(string(runes[best:])),
	}
	out := make([]string, 0, 2)
	for _, p := range parts {
		if p == "" {
			continue
		}
		out = append(out, cadenzaEllipsis(p, maxRunes))
	}
	return out
}

func cadenzaBreakRune(r rune) bool {
	switch r {
	case ' ', '\t', '，', '。', '、', '；', '！', '？', ',', '.', ';', '!', '?', '/', '·':
		return true
	}
	return false
}

// cadenzaEllipsis 把超长文本截到 maxRunes 个字符（含省略号）。
func cadenzaEllipsis(text string, maxRunes int) string {
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}
	if maxRunes <= 1 {
		return "…"
	}
	return string(runes[:maxRunes-1]) + "…"
}
