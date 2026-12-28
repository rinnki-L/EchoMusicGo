package ui

// 回环皮肤（claddagh）的纯布局函数：倾斜椭圆环的几何、一行字的弧长排布、
// 长句压缩、前后句的窗口淡出、窄窗降级与纵向堆叠计划。
//
// 几何参考 Folia 0.8.6 src/components/visualizer/claddagh/（AGPL-3.0）：
// 字素沿椭圆环按自身宽度铺开，行与行相隔半圈（π）；但这里只做 Cloudy
// 风格的 2D 投影（字号/透明度/旋转），不搬 React 的逐字 3D 变换与滤镜。
// 全部函数不依赖 *ui.Context，便于 table-driven 单测。

import (
	"math"
	"time"
)

const (
	// claddaghLinePitch 是相邻两句在环上的角距：半圈。当前句在前方，
	// 下一句在背面，换句时环转过 π。
	claddaghLinePitch = math.Pi
	// claddaghMaxArcSpan 是一行字最多铺开的弧角，超过就等比缩小字号，
	// 避免长句绕满整圈后前后字重叠。
	claddaghMaxArcSpan = 3.2
	// claddaghTiltDeg 是椭圆长轴的倾斜角（屏幕坐标，负值向右上抬）。
	claddaghTiltDeg = -12.0
	// claddaghArcRatio 是短轴/长轴比：Folia 用 0.09 做极扁的弧线，
	// 这里取 0.12，让当前句贴近环心、前后句的旋转又能读出来。
	claddaghArcRatio = 0.12
)

// claddaghRingGeom 是一帧回环的几何参数。
type claddaghRingGeom struct {
	cx, cy, rx, ry float64
	font           float32
	tilt           float64
}

// claddaghGeomFor 按内容区（不含 96 顶栏与窗口外边）的高度算环心、
// 长短轴与基准字号；顶部再留标题、底部留进度与控件（与 KTV/照片墙皮肤
// 一致）。调用方必须传内容区高度，不能传整窗高度。
func claddaghGeomFor(w, h float32) claddaghRingGeom {
	const top, bottom = float32(56), float32(122)
	areaH := max(float32(1), h-top-bottom)
	rx := math.Min(float64(w)*0.37, math.Min(float64(areaH)*1.55, 500))
	if rx < 90 {
		rx = 90
	}
	ry := rx * claddaghArcRatio
	font := clampF32(float32(rx*0.115), 22, 46)
	return claddaghRingGeom{
		cx:   float64(w) / 2,
		cy:   float64(top) + float64(areaH)*0.46,
		rx:   rx,
		ry:   ry,
		font: font,
		tilt: claddaghTiltDeg,
	}
}

// point 返回环上角度 theta 的屏幕坐标；theta=0 是椭圆前端（靠近观众）。
func (g claddaghRingGeom) point(theta float64) (float64, float64) {
	x0 := math.Sin(theta) * g.rx
	y0 := math.Cos(theta) * g.ry
	sin, cos := math.Sincos(g.tilt * math.Pi / 180)
	return g.cx + x0*cos - y0*sin, g.cy + x0*sin + y0*cos
}

// claddaghFitScale 返回长句压缩系数：总宽超过弧长上限时小于 1。
func claddaghFitScale(totalWidth, radius float32, maxSpan float64) float32 {
	if totalWidth <= 0 || radius <= 0 || maxSpan <= 0 {
		return 1
	}
	span := float64(totalWidth / radius)
	if span <= maxSpan {
		return 1
	}
	return float32(maxSpan / span)
}

// claddaghArcPlan 是一行字在环上的角度计划。
type claddaghArcPlan struct {
	Angles []float64 // 每个字素中心相对本行中心的角位置（弧度）
	Span   float64   // 整行铺开的弧角
	Fit    float32   // 字号/字距压缩系数
}

// claddaghArcPlanFor 按字素宽度铺开一行：字素中心按累计宽度落在环弧上，
// 长句等比压缩到 maxSpan 以内。
func claddaghArcPlanFor(widths []float32, spacing, radius float32, maxSpan float64) claddaghArcPlan {
	n := len(widths)
	if n == 0 || radius <= 0 {
		return claddaghArcPlan{Fit: 1}
	}
	total := spacing * float32(n-1)
	for _, w := range widths {
		total += w
	}
	fit := claddaghFitScale(total, radius, maxSpan)
	span := float64(total*fit) / float64(radius)
	angles := make([]float64, n)
	cursor := float32(0)
	for i, w := range widths {
		sw := w * fit
		center := cursor + sw/2
		angles[i] = float64(center/radius) - span/2
		cursor += sw + spacing*fit
	}
	return claddaghArcPlan{Angles: angles, Span: span, Fit: fit}
}

// claddaghDepth 返回环上 theta 处的投影深度 D（1 前端 / 0 背面）、
// 字号缩放与透明度乘数。三角函数连续，换句旋转时不会跳变。
func claddaghDepth(theta float64) (depth, scale, opacity float32) {
	d := float32((math.Cos(theta) + 1) / 2)
	scale = 0.28 + 0.82*float32(math.Pow(float64(d), 1.3))
	opacity = 0.12 + 0.88*float32(math.Pow(float64(d), 1.6))
	return d, scale, opacity
}

// claddaghReadableAngle 把切线角收敛到 [-90,90]，避免字倒立。
func claddaghReadableAngle(deg float64) float64 {
	for deg > 90 {
		deg -= 180
	}
	for deg < -90 {
		deg += 180
	}
	return deg
}

// claddaghLineOpacity 返回第 line 句相对当前句 cur 的窗口淡出系数。
// turn 是环当前转角（弧度）：离当前句越远越淡，已过去的句子转走后完全消失。
func claddaghLineOpacity(line, cur int, turn float64) float32 {
	diff := math.Abs(turn-float64(line)*claddaghLinePitch) / claddaghLinePitch
	fade := clampF32(float32(2-diff), 0, 1)
	if line < cur {
		fade *= clampF32(float32(1-diff), 0, 1)
	}
	if line > cur {
		// 下一句在背面等待；当它接近正面时快速淡入，避免和当前句叠字。
		fade *= 0.85 * clampF32(float32(diff/0.28), 0, 1)
	}
	return fade
}

// claddaghNarrow 判断是否降级为纵向堆叠：窄窗或过矮时环上的字会挤成一团。
func claddaghNarrow(w, h float32) bool {
	return w < 640 || h < 360
}

// claddaghStackPlacement 是窄窗纵向布局里的一句：字号缩放与透明度。
type claddaghStackPlacement struct {
	Index   int
	Scale   float32
	Opacity float32
}

// claddaghStackPlan 取当前句前后各两句，返回纵向堆叠计划；当前句居中。
// 纵向位置由调用方按实际文本高度另行计算（claddaghStackTops）。
func claddaghStackPlan(cur, total int) []claddaghStackPlacement {
	if total <= 0 {
		return nil
	}
	if cur < 0 {
		cur = 0
	}
	if cur >= total {
		cur = total - 1
	}
	scales := [5]float32{0.62, 0.78, 1, 0.78, 0.62}
	opacities := [5]float32{0.25, 0.5, 1, 0.5, 0.25}
	out := make([]claddaghStackPlacement, 0, 5)
	for d := -2; d <= 2; d++ {
		i := cur + d
		if i < 0 || i >= total {
			continue
		}
		out = append(out, claddaghStackPlacement{
			Index:   i,
			Scale:   scales[d+2],
			Opacity: opacities[d+2],
		})
	}
	return out
}

// claddaghStackTops 按每行实际高度把行依次排开：cur 是 heights 里当前句
// 的下标，尽量让当前句中心落在 centerY；整组超出 [minY,maxY] 时整体
// 平移，保证不压到底部控件。返回每行的顶边 y。
func claddaghStackTops(heights []float32, cur int, centerY, gap, minY, maxY float32) []float32 {
	n := len(heights)
	if n == 0 {
		return nil
	}
	if cur < 0 {
		cur = 0
	}
	if cur >= n {
		cur = n - 1
	}
	total := gap * float32(n-1)
	for _, h := range heights {
		total += h
	}
	above := gap * float32(cur)
	for i := 0; i < cur; i++ {
		above += heights[i]
	}
	start := centerY - heights[cur]/2 - above
	if maxY > minY && total <= maxY-minY {
		start = clampF32(start, minY, maxY-total)
	} else if start < minY {
		start = minY
	}
	tops := make([]float32, n)
	y := start
	for i, h := range heights {
		tops[i] = y
		y += h + gap
	}
	return tops
}

// claddaghLineProgress 返回当前句的演唱进度 0..1：有逐字片段按片段时长
// 插值，否则按本句到下一句的间隔均分。
func claddaghLineProgress(line LyricLine, nextAt, pos time.Duration) float64 {
	if pos <= line.At {
		return 0
	}
	if len(line.Words) > 0 {
		total := float64(len(line.Words))
		done := 0.0
		for i, word := range line.Words {
			dur := word.Duration
			if dur <= 0 {
				dur = 100 * time.Millisecond
			}
			if pos < word.At {
				break
			}
			if pos < word.At+dur {
				done = float64(i) + float64(pos-word.At)/float64(dur)
				return clampF64(done/total, 0, 1)
			}
			done = float64(i + 1)
		}
		return clampF64(done/total, 0, 1)
	}
	end := nextAt
	if end <= line.At {
		end = line.At + 5*time.Second
	}
	return clampF64(float64(pos-line.At)/float64(end-line.At), 0, 1)
}

// claddaghWordTurn 返回演唱进度对应的环转角偏移：进度 0 时首个字素在
// 正前端，进度 1 时最后一个字素到正前端，整句随演唱从右向左滑过。
func claddaghWordTurn(progress, span float64) float64 {
	return (clampF64(progress, 0, 1) - 0.5) * span
}

func clampF64(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(v, hi))
}
