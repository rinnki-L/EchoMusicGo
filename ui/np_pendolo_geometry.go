package ui

// 时计皮肤的纯几何/布局：不碰 ui.Context，便于表驱动测试。
//
// 布局模型对齐 Folia pendolo（AGPL-3.0）的「轮盘 + 右侧弧线歌词」：
// 表盘偏左，焦点句在 0°（水平向右），后续句沿圆弧向下，句间距至少一个
// 基础角度，行高较大时自动撑开；表盘、弧角、字号随窗口尺寸收缩。
// 只做二维近似，不搬 Three.js/Pixi 的透视与着色器。

import (
	"math"
	"time"
)

// pendoloLineWindow 是焦点句两侧参与布局的最大行数（与上游的 17 行窗口一致）。
const pendoloLineWindow = 8

// pendoloDialLayout 是一帧时计皮肤里表盘与歌词环的尺寸。
type pendoloDialLayout struct {
	W, H float32
	// CX/CY 是表盘圆心。
	CX, CY float32
	// DialR 是主齿轮半径，RingR 是歌词锚点所在环半径。
	DialR, RingR float32
	// TextW 是歌词块的最大宽度。
	TextW float32
	// ArcDeg 是歌词弧线总角度（焦点句在 0°）。
	ArcDeg float32
	// LineCount 是弧线视觉窗口的句数（9/7/5）。
	LineCount int
	// Detail 0=最小 1=简化 2=完整。
	Detail int
	// FontScale 是歌词字号倍率。
	FontScale float32
}

// pendoloLineSpec 是一句参与布局的歌词（正文 + 可选译文）。
type pendoloLineSpec struct {
	Text        string
	Translation string
}

// pendoloTextMeasurer 由 ui.Context.MeasureText 适配而来；纯布局测试可注入假测量。
type pendoloTextMeasurer func(text string, size float32, weight int, maxWidth float32) (w, h float32)

// pendoloTextBlock 是一句歌词（含译文）的测量结果。
type pendoloTextBlock struct {
	MainSize, SubSize float32
	MainH, SubH       float32
	Gap               float32
	Height            float32
}

// pendoloSlot 是一句歌词在弧线上的位置与高亮状态。
type pendoloSlot struct {
	Index    int
	Angle    float32 // 弧度；0 是焦点句
	AngleDeg float32
	X, Y     float32 // 歌词锚点（环上）
	TextX    float32 // 文本块左上角
	TextY    float32
	Width    float32
	Height   float32
	Alpha    float32
	Active   bool
	Visible  bool
	Block    pendoloTextBlock
}

// pendoloLayoutFor 按窗口尺寸与细节档计算表盘布局。
func pendoloLayoutFor(w, h float32, detail int) pendoloDialLayout {
	if w <= 0 || h <= 0 {
		return pendoloDialLayout{}
	}
	detail = max(0, min(detail, 2))
	narrow := w < 720 || h < 420
	cx := w * 0.20
	if narrow {
		cx = w * 0.17
	}
	dialR := min(w*0.30, h*0.44)
	if narrow {
		dialR = min(w*0.26, h*0.40)
	}
	dialR = max(dialR, 56)
	ringR := dialR * 1.14
	textW := w - (cx + ringR + 22) - 26
	if textW < 120 {
		textW = max(120, w*0.30)
	}
	arcDeg, lineCount := float32(100), 9
	if narrow {
		arcDeg, lineCount = 92, 7
	}
	if w < 520 || h < 340 {
		lineCount = 5
	}
	fontScale := clampF32(min(w, h)/560, 0.78, 1.18)
	return pendoloDialLayout{
		W: w, H: h,
		CX: cx, CY: h * 0.5,
		DialR: dialR, RingR: ringR,
		TextW: textW, ArcDeg: arcDeg,
		LineCount: lineCount, Detail: detail,
		FontScale: fontScale,
	}
}

// pendoloDetailFor 决定齿轮细节：大窗完整，小窗简化/最小；减弱动效再降一档。
func pendoloDetailFor(w, h float32, reduced bool) int {
	detail := 2
	if w < 980 || h < 560 {
		detail = 1
	}
	if w < 720 || h < 400 {
		detail = 0
	}
	if reduced && detail > 0 {
		detail--
	}
	return detail
}

// pendoloFrameInterval 是时计皮肤的刷新间隔：细节越少越快收，减弱动效降到 10fps。
func pendoloFrameInterval(detail int, reduced bool) time.Duration {
	if reduced {
		return 100 * time.Millisecond
	}
	switch detail {
	case 2:
		return 33 * time.Millisecond
	case 1:
		return 45 * time.Millisecond
	default:
		return 66 * time.Millisecond
	}
}

// pendoloLineScale 是离焦点越远的字号倍率。
func pendoloLineScale(distance int) float32 {
	if distance <= 0 {
		return 1
	}
	return max(0.76, 1-float32(distance)*0.055)
}

// pendoloMeasureBlock 测量一句歌词（当前句字号更大），含译文高度。
func pendoloMeasureBlock(spec pendoloLineSpec, active bool, width, fontScale float32, measure pendoloTextMeasurer) pendoloTextBlock {
	if width < 40 {
		width = 40
	}
	mainSize, weight := 20*fontScale, 700
	if active {
		mainSize, weight = 28*fontScale, 800
	}
	_, mainH := measure(spec.Text, mainSize, weight, width)
	if mainH <= 0 {
		mainH = mainSize * 1.2
	}
	block := pendoloTextBlock{MainSize: mainSize, MainH: mainH, Height: mainH}
	if spec.Translation != "" {
		subSize := 12.5 * fontScale
		_, subH := measure(spec.Translation, subSize, 500, width)
		if subH <= 0 {
			subH = subSize * 1.2
		}
		block.SubSize, block.SubH = subSize, subH
		block.Gap = 3 * fontScale
		block.Height = mainH + block.Gap + subH
	}
	return block
}

// pendoloArcSlots 计算焦点句附近的歌词槽位：焦点句在 0°，前后按行高撑开，
// 再叠加 anchor 的连续位移（换句弹簧动画）。窗口外的句子不返回。
func pendoloArcSlots(specs []pendoloLineSpec, active int, anchor float32, l pendoloDialLayout, measure pendoloTextMeasurer) []pendoloSlot {
	if len(specs) == 0 || l.RingR <= 0 || measure == nil {
		return nil
	}
	if active < 0 {
		active = 0
	}
	if active >= len(specs) {
		active = len(specs) - 1
	}
	first := max(0, active-pendoloLineWindow)
	last := min(len(specs)-1, active+pendoloLineWindow)
	n := last - first + 1
	heights := make([]float32, n)
	scales := make([]float32, n)
	blocks := make([]pendoloTextBlock, n)
	for i := first; i <= last; i++ {
		at := i - first
		scales[at] = pendoloLineScale(npAbsInt(i - active))
		blocks[at] = pendoloMeasureBlock(specs[i], i == active, l.TextW, l.FontScale*scales[at], measure)
		heights[at] = blocks[at].Height
	}
	ai := active - first
	step := l.ArcDeg * math.Pi / 180 / float32(max(1, l.LineCount-1))
	angles := make([]float32, n)
	angles[ai] = 0
	gap := 18 * l.FontScale
	for i := ai + 1; i < n; i++ {
		spacing := (heights[i-1] + heights[i] + gap) / (2 * l.RingR)
		angles[i] = angles[i-1] + max(step, spacing)
	}
	for i := ai - 1; i >= 0; i-- {
		spacing := (heights[i+1] + heights[i] + gap) / (2 * l.RingR)
		angles[i] = angles[i+1] - max(step, spacing)
	}
	// 连续 anchor 让整条轨道平滑转动；active 与 anchor 的差值乘基础步长即可。
	shift := (float32(active) - anchor) * step
	limit := l.ArcDeg * math.Pi / 180 * 0.5 * 1.18
	out := make([]pendoloSlot, 0, n)
	for i := first; i <= last; i++ {
		at := i - first
		angle := angles[at] + shift
		if float32(math.Abs(float64(angle))) > limit {
			continue
		}
		dist := npAbsInt(i - active)
		alpha := float32(math.Max(0.10, math.Pow(math.Cos(float64(angle)*0.75), 2.5)*(1-0.14*float64(dist))))
		block := blocks[at]
		x := l.CX + l.RingR*float32(math.Cos(float64(angle)))
		y := l.CY + l.RingR*float32(math.Sin(float64(angle)))
		out = append(out, pendoloSlot{
			Index: i,
			Angle: angle, AngleDeg: angle * 180 / math.Pi,
			X: x, Y: y,
			TextX: x + 16*l.FontScale,
			TextY: y - block.Height/2,
			Width: l.TextW, Height: block.Height,
			Alpha:  alpha,
			Active: i == active, Visible: true,
			Block: block,
		})
	}
	return out
}

// pendoloHitTest 把指针位置映射到歌词槽位；文本随弧线旋转，所以先绕锚点
// 反向旋转到文本本地坐标，再用近似行框判断。返回下标，未命中返回 -1。
func pendoloHitTest(slots []pendoloSlot, x, y float32) int {
	best, bestScore := -1, float32(math.MaxFloat32)
	for _, slot := range slots {
		if !slot.Visible {
			continue
		}
		rot := -slot.Angle * 0.28
		c, s := float32(math.Cos(float64(rot))), float32(math.Sin(float64(rot)))
		dx, dy := x-slot.X, y-slot.Y
		lx := dx*c - dy*s
		ly := dx*s + dy*c
		const pad = 4
		if lx < 10-pad || lx > 10+slot.Width+pad || ly < -slot.Height/2-pad || ly > slot.Height/2+pad {
			continue
		}
		score := npAbs32(lx-10-slot.Width/2) + npAbs32(ly)
		if score < bestScore {
			best, bestScore = slot.Index, score
		}
	}
	return best
}

// npAbsInt 是 int 绝对值（布局窗口用）。
func npAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
