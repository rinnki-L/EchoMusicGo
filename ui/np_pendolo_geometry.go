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

// pendoloLineSpec 是一句参与布局的歌词（正文 + 可选音译/译文）。
type pendoloLineSpec struct {
	Text         string
	Translation  string
	Romanization string
}

// pendoloTextMeasurer 由 ui.Context.MeasureText 适配而来；纯布局测试可注入假测量。
type pendoloTextMeasurer func(text string, size float32, weight int, maxWidth float32) (w, h float32)

// pendoloTextBlock 是一句歌词（含音译/译文）的测量结果。
type pendoloTextBlock struct {
	MainSize, SubSize, RomSize float32
	MainH, SubH, RomH          float32
	Gap                        float32
	Height                     float32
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
	// TextGap 是锚点到文本块左缘的距离（随字号缩放），命中测试共用。
	TextGap float32
	Active  bool
	Visible bool
	Block   pendoloTextBlock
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

// pendoloFrameInterval 是时计皮肤的刷新间隔：细节越少越快收；减弱动效时
// 相位冻结，只保留 4fps 更新歌词高亮。
func pendoloFrameInterval(detail int, reduced bool) time.Duration {
	if reduced {
		return 250 * time.Millisecond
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

// pendoloMeasureBlock 测量一句歌词（当前句字号更大），含音译/译文高度。
// 长句、长音译/译文最多按 3/2/2 行计高，绘制时再裁到块高，避免把下面
// 的句子挤出弧线。
func pendoloMeasureBlock(spec pendoloLineSpec, active bool, width, fontScale float32, measure pendoloTextMeasurer) pendoloTextBlock {
	if width < 40 {
		width = 40
	}
	const maxMainLines, maxSubLines = 3, 2
	mainSize, weight := 20*fontScale, 700
	if active {
		mainSize, weight = 28*fontScale, 800
	}
	_, mainH := measure(spec.Text, mainSize, weight, width)
	if mainH <= 0 {
		mainH = mainSize * 1.2
	}
	mainH = min(mainH, mainSize*1.2*maxMainLines)
	block := pendoloTextBlock{MainSize: mainSize, MainH: mainH, Height: mainH}
	block.Gap = 3 * fontScale
	if spec.Romanization != "" {
		romSize := 11.5 * fontScale
		_, romH := measure(spec.Romanization, romSize, 500, width)
		if romH <= 0 {
			romH = romSize * 1.2
		}
		block.RomSize = romSize
		block.RomH = min(romH, romSize*1.2*maxSubLines)
		block.Height += block.Gap + block.RomH
	}
	if spec.Translation != "" {
		subSize := 12.5 * fontScale
		_, subH := measure(spec.Translation, subSize, 500, width)
		if subH <= 0 {
			subH = subSize * 1.2
		}
		block.SubSize, block.SubH = subSize, min(subH, subSize*1.2*maxSubLines)
		block.Height += block.Gap + block.SubH
	}
	return block
}

// pendoloArcScratch 是每帧复用的弧线布局临时切片（UI 线程单线程使用）。
type pendoloArcScratch struct {
	heights []float32
	scales  []float32
	blocks  []pendoloTextBlock
	angles  []float32
	slots   []pendoloSlot
}

// pendoloArcSlots 计算焦点句附近的歌词槽位：焦点句在 0°，前后按行高撑开，
// 再叠加 anchor 的连续位移（换句弹簧动画）。窗口外的句子不返回。
func pendoloArcSlots(specs []pendoloLineSpec, active int, anchor float32, l pendoloDialLayout, measure pendoloTextMeasurer) []pendoloSlot {
	var scratch pendoloArcScratch
	return pendoloArcSlotsInto(&scratch, specs, active, anchor, l, measure)
}

// pendoloArcSlotsInto 是 pendoloArcSlots 的可复用版本；scratch 为空时新建。
func pendoloArcSlotsInto(scratch *pendoloArcScratch, specs []pendoloLineSpec, active int, anchor float32, l pendoloDialLayout, measure pendoloTextMeasurer) []pendoloSlot {
	if len(specs) == 0 || l.RingR <= 0 || measure == nil {
		return nil
	}
	if scratch == nil {
		scratch = &pendoloArcScratch{}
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
	if cap(scratch.heights) < n {
		scratch.heights = make([]float32, n)
	} else {
		scratch.heights = scratch.heights[:n]
	}
	if cap(scratch.scales) < n {
		scratch.scales = make([]float32, n)
	} else {
		scratch.scales = scratch.scales[:n]
	}
	if cap(scratch.blocks) < n {
		scratch.blocks = make([]pendoloTextBlock, n)
	} else {
		scratch.blocks = scratch.blocks[:n]
	}
	if cap(scratch.angles) < n {
		scratch.angles = make([]float32, n)
	} else {
		scratch.angles = scratch.angles[:n]
	}
	for i := first; i <= last; i++ {
		at := i - first
		scratch.scales[at] = pendoloLineScale(npAbsInt(i - active))
		scratch.blocks[at] = pendoloMeasureBlock(specs[i], i == active, l.TextW, l.FontScale*scratch.scales[at], measure)
		scratch.heights[at] = scratch.blocks[at].Height
	}
	ai := active - first
	step := l.ArcDeg * math.Pi / 180 / float32(max(1, l.LineCount-1))
	scratch.angles[ai] = 0
	gap := 18 * l.FontScale
	for i := ai + 1; i < n; i++ {
		spacing := (scratch.heights[i-1] + scratch.heights[i] + gap) / (2 * l.RingR)
		scratch.angles[i] = scratch.angles[i-1] + max(step, spacing)
	}
	for i := ai - 1; i >= 0; i-- {
		spacing := (scratch.heights[i+1] + scratch.heights[i] + gap) / (2 * l.RingR)
		scratch.angles[i] = scratch.angles[i+1] - max(step, spacing)
	}
	// 连续 anchor 让整条轨道平滑转动；active 与 anchor 的差值乘基础步长即可。
	shift := (float32(active) - anchor) * step
	limit := l.ArcDeg * math.Pi / 180 * 0.5 * 1.18
	out := scratch.slots[:0]
	for i := first; i <= last; i++ {
		at := i - first
		angle := scratch.angles[at] + shift
		if float32(math.Abs(float64(angle))) > limit {
			continue
		}
		dist := npAbsInt(i - active)
		alpha := float32(math.Max(0.10, math.Pow(math.Cos(float64(angle)*0.75), 2.5)*(1-0.14*float64(dist))))
		block := scratch.blocks[at]
		x := l.CX + l.RingR*float32(math.Cos(float64(angle)))
		y := l.CY + l.RingR*float32(math.Sin(float64(angle)))
		textGap := 16 * l.FontScale
		out = append(out, pendoloSlot{
			Index: i,
			Angle: angle, AngleDeg: angle * 180 / math.Pi,
			X: x, Y: y,
			TextX: x + textGap,
			TextY: y - block.Height/2,
			Width: l.TextW, Height: block.Height,
			Alpha:   alpha,
			TextGap: textGap,
			Active:  i == active, Visible: true,
			Block: block,
		})
	}
	scratch.slots = out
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
		if lx < slot.TextGap-pad || lx > slot.TextGap+slot.Width+pad || ly < -slot.Height/2-pad || ly > slot.Height/2+pad {
			continue
		}
		score := npAbs32(lx-slot.TextGap-slot.Width/2) + npAbs32(ly)
		if score < bestScore {
			best, bestScore = slot.Index, score
		}
	}
	return best
}

// pendoloGearAngles 是一帧各齿轮的旋转角，单位**度**——ui.Rotation 的入参
// 是度数，所有画齿轮的地方只能从这里取值，避免又混入弧度。
type pendoloGearAngles struct {
	Main, Balance, Trans, Second, Orbit, Planet float32
}

// pendoloDegrees 把弧度换成 ui.Rotation 需要的度数。
func pendoloDegrees(rad float32) float32 { return rad * 180 / math.Pi }

// pendoloGearAnglesFor 按机芯相位与歌词锚点计算齿轮角度（度）。
// 摆轮只受相位驱动：歌词页拿不到实时低频（npBass 仅分析页更新），
// 不再假装有音频响应。
func pendoloGearAnglesFor(phase float64, anchor float32) pendoloGearAngles {
	mainRad := float32(phase)*0.10 - anchor*0.06
	balanceRad := mainRad*0.7 + float32(math.Sin(phase*1.9))*0.16
	transRad := -mainRad*1.4 + float32(phase)*0.35
	secondRad := float32(phase) * 2 * math.Pi / 15
	return pendoloGearAngles{
		Main:    pendoloDegrees(mainRad),
		Balance: pendoloDegrees(balanceRad),
		Trans:   pendoloDegrees(transRad),
		Second:  pendoloDegrees(secondRad),
		Orbit:   pendoloDegrees(mainRad * 0.4),
		Planet:  pendoloDegrees(-mainRad * 3),
	}
}

// npAbsInt 是 int 绝对值（布局窗口用）。
func npAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
