package ui

// 镜台（diorama）播放页皮肤的纯几何与布局：3D 点云、相机路径、透视投影、
// 歌词字块的空间摆位与命中。渲染在 np_diorama.go；本文件不 import mygo/ui，
// 便于用表驱动测试钉住投影、相机、长句收缩、窄窗与命中这些纯逻辑。
//
// 设计对照 Folia 0.8.6 的 visualizer/diorama（AGPL-3.0，只读参考）：
//   - 歌词沿一条弯曲的「廊道」摆开，当前句在镜头正前方，前后句沿弧线后退。
//   - 相机带缓慢的横移/升降/偏航，粒子按 x/y/z 透视投影，近大远小、亮度随深度衰减。
//   - 这里用纯 Go 2D 投影模拟 2.5D，不做 Three.js 的网格/着色器；点云用确定性
//     基元（球/环/柱/散点）叠出来，字体测量与几何缓存留在 Shell 状态里。

import (
	"math"
	"strings"
	"time"
)

// ---- 画质档位 ---------------------------------------------------------------

// 镜台是高负载样式：小窗与 ReduceMotion 下同时减粒子数和帧率。
const (
	dioQualityFull = iota
	dioQualityReduced
	dioQualityMinimal
)

type dioQuality struct {
	Level           int
	Formations      int
	FormationPoints int
	Dust            int
	FPS             int
	Reflect         bool
}

// dioQualityFor 按窗口尺寸和动效档位挑画质。motionLevel: 0=完整 1=简洁 2=关闭。
func dioQualityFor(w, h float32, reduceMotion bool, motionLevel int) dioQuality {
	switch {
	case reduceMotion || motionLevel >= motionOff:
		return dioQuality{Level: dioQualityMinimal, Formations: 3, FormationPoints: 72, Dust: 24, FPS: 8}
	case w < 720 || h < 470:
		// 小窗优先于 motionLite：小窗 + 简洁也不反向加回粒子。
		return dioQuality{Level: dioQualityReduced, Formations: 4, FormationPoints: 150, Dust: 50, FPS: 15}
	case motionLevel == motionLite:
		return dioQuality{Level: dioQualityReduced, Formations: 5, FormationPoints: 200, Dust: 60, FPS: 15, Reflect: true}
	case w < 960 || h < 620:
		return dioQuality{Level: dioQualityReduced, Formations: 6, FormationPoints: 300, Dust: 90, FPS: 20, Reflect: true}
	}
	return dioQuality{Level: dioQualityFull, Formations: 8, FormationPoints: 480, Dust: 160, FPS: 30, Reflect: true}
}

func dioPointTotal(q dioQuality) int { return q.FormationPoints + q.Dust }

// ---- 三维向量与相机 ---------------------------------------------------------

type dioVec3 struct {
	X, Y, Z float32
}

type dioCamera struct {
	Pos   dioVec3
	Yaw   float32 // 绕 Y 轴，正面向右转（弧度）
	Pitch float32 // 绕相机右轴，正看向上（弧度）
	FOV   float32 // 垂直视场角（度）
}

func dioSinCos(v float64) (float32, float32) {
	s, c := math.Sincos(v)
	return float32(s), float32(c)
}

// dioCameraAt 是相机沿歌曲进度缓缓穿行的路径：横移/升降/前后呼吸都由慢正弦叠加，
// 偏航与俯仰保持很小（≤约 4°），保证歌词始终在画面中央附近可读。
func dioCameraAt(progress, t float32, seed uint64) dioCamera {
	if progress < 0 {
		progress = 0
	}
	ph := float32(seed%10007) / 10007 * 6.2831853
	s1, _ := dioSinCos(float64(progress*0.37 + ph))
	s2, _ := dioSinCos(float64(progress*0.23 + ph*1.3))
	s3, _ := dioSinCos(float64(t*0.17 + ph))
	s4, _ := dioSinCos(float64(t*0.13 + ph))
	s5, _ := dioSinCos(float64(t*0.05 + ph))
	y1, _ := dioSinCos(float64(progress*0.19 + ph*0.7))
	y2, _ := dioSinCos(float64(t * 0.09))
	p1, _ := dioSinCos(float64(progress*0.11 + ph*1.9))
	p2, _ := dioSinCos(float64(t * 0.07))
	return dioCamera{
		Pos: dioVec3{
			X: 0.55*s1 + 0.08*s3,
			Y: 0.12 + 0.30*s2 + 0.04*s4,
			Z: 0.18 * s5,
		},
		Yaw:   0.05*y1 + 0.01*y2,
		Pitch: 0.03*p1 + 0.008*p2,
		FOV:   dioDefaultFOV,
	}
}

const dioDefaultFOV = 54

type dioProjected struct {
	X, Y    float32
	Scale   float32 // 像素 / 世界单位
	Depth   float32
	Visible bool
}

const dioNearClip = 0.15

// dioProject 把世界坐标按相机的偏航/俯仰和平移投到 2D 屏幕。
func dioProject(cam dioCamera, p dioVec3, w, h float32) dioProjected {
	dx, dy, dz := p.X-cam.Pos.X, p.Y-cam.Pos.Y, p.Z-cam.Pos.Z
	sy, cy := dioSinCos(float64(cam.Yaw))
	sp, cp := dioSinCos(float64(cam.Pitch))
	vx := dx*cy - dz*sy
	vy := -dx*sy*sp + dy*cp - dz*cy*sp
	vz := dx*sy*cp + dy*sp + dz*cy*cp
	if vz <= dioNearClip {
		return dioProjected{Depth: vz}
	}
	fov := cam.FOV
	if fov <= 0 || fov >= 179 {
		fov = dioDefaultFOV
	}
	focal := (h * 0.5) / float32(math.Tan(float64(fov)*math.Pi/360))
	scale := focal / vz
	x := w*0.5 + vx*scale
	y := h*0.5 - vy*scale
	margin := max(w, h) * 0.65
	return dioProjected{
		X: x, Y: y, Scale: scale, Depth: vz,
		Visible: x > -margin && x < w+margin && y > -margin && y < h+margin,
	}
}

// ---- 歌词廊道 ---------------------------------------------------------------

// 每行沿一条很缓的弧线摆开：当前句最近，前后句的半径逐行增加，因此投影后
// 同时变小、变淡，形成「前后句在空间里后退」的层次。
const (
	dioStageRadius    = 6.4
	dioStageDepthStep = 1.05
	dioStageArc       = 0.125
	dioStageVert      = 1.32
	dioTextFitWidth   = 0.86
	dioTextMinFont    = 11
)

func dioStagePoint(offset float32, seed uint64) dioVec3 {
	ph := float32(seed%9973) / 9973 * 6.2831853
	arc := offset * dioStageArc
	rad := dioStageRadius + float32(math.Abs(float64(offset)))*dioStageDepthStep
	sinA, cosA := dioSinCos(float64(arc))
	jitter, _ := dioSinCos(float64(offset*0.9 + ph*1.7))
	lift, _ := dioSinCos(float64(arc*1.7 + ph))
	edge := min(float32(1), float32(math.Abs(float64(offset))))
	return dioVec3{
		X: sinA*rad + 0.18*jitter*edge,
		Y: -offset*dioStageVert + 0.10*lift*edge,
		Z: cosA * rad,
	}
}

// ---- 文本布局 ---------------------------------------------------------------

type dioTextKind uint8

const (
	dioTextLyric dioTextKind = iota
	dioTextTranslation
	dioTextRomanization
)

type dioTextPlane struct {
	Line     int
	Kind     dioTextKind
	Text     string
	X, Y     float32 // 文字中心
	W, H     float32
	Font     float32
	Weight   int
	Opacity  float32
	Depth    float32
	Roll     float32 // 屏幕内旋转（度）
	Active   bool
	Emphasis bool // 当前句最后一行：唯一强调线/下划线
	Hit      bool
}

type dioRect struct {
	X, Y, W, H float32
}

func (r dioRect) contains(x, y float32) bool {
	return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

func (p dioTextPlane) rect() dioRect {
	return dioRect{X: p.X - p.W/2 - 6, Y: p.Y - p.H/2 - 4, W: p.W + 12, H: p.H + 8}
}

// dioMeasure 返回文字在给定字号/字重下的宽高；生产端走 Shell 的测量缓存。
type dioMeasure func(text string, size float32, weight int) (w, h float32)

func dioWindowFor(q dioQuality) (behind, ahead int) {
	switch q.Level {
	case dioQualityMinimal:
		return 1, 1
	case dioQualityReduced:
		return 1, 2
	default:
		return 2, 3
	}
}

func dioLineOpacity(offset int) float32 {
	switch offset {
	case 0:
		return 1
	case -1:
		return 0.32
	case 1:
		return 0.36
	case -2:
		return 0.13
	case 2:
		return 0.16
	case -3:
		return 0.05
	case 3:
		return 0.07
	}
	return 0
}

func dioClamp01(v float32) float32 { return min(1, max(0, v)) }

func dioSmoothstep(lo, hi, v float32) float32 {
	if hi <= lo {
		return 0
	}
	t := dioClamp01((v - lo) / (hi - lo))
	return t * t * (3 - 2*t)
}

// dioDepthLife 让太近/太远的字块淡出：近处不糊脸，远处融进雾里。
func dioDepthLife(depth float32) float32 {
	near := dioSmoothstep(1.2, 2.4, depth)
	far := 1 - dioSmoothstep(20, 30, depth)
	return near * far
}

func dioSnapFont(v float32) float32 {
	return float32(math.Round(float64(v)*2)) / 2
}

const (
	dioTextMargin  = 10
	dioTextLineGap = 6
)

// dioTextMaxWidth 是字块能用的最大安全宽度：窗口宽减左右留白，再乘取景
// 占比。它不包含相机的横向偏移；中心另由 dioClampTextX 按 proj.X 收紧。
func dioTextMaxWidth(w float32) float32 {
	if w <= 2*dioTextMargin {
		return max(0, w-2)
	}
	return min(w*dioTextFitWidth, w-2*dioTextMargin)
}

// dioTextMaxWidthAt 按投影中心 proj.X 先算左右可用宽度；靠近边缘时给一个
// 半窗下限，随后由 dioClampTextX 把整块向中间让位，避免缩成细条。
func dioTextMaxWidthAt(projX, w float32) float32 {
	full := dioTextMaxWidth(w)
	if w <= 2*dioTextMargin {
		return full
	}
	left := max(0, projX-dioTextMargin)
	right := max(0, w-dioTextMargin-projX)
	avail := 2 * min(left, right)
	if avail >= full || avail < full*0.5 {
		return full
	}
	return avail
}

// dioClampTextX 把字块中心从投影点 proj.X 收进 [margin, w-margin]：
// 短句尽量保留镜头横向偏移，长句向中间让位，保证整块 left>=0 且 right<=w。
func dioClampTextX(projX, blockW, w float32) float32 {
	if w <= 2*dioTextMargin {
		return w / 2
	}
	half := blockW / 2
	minX := dioTextMargin + half
	maxX := w - dioTextMargin - half
	if minX > maxX {
		return w / 2
	}
	return min(max(projX, minX), maxX)
}

// dioHasText 报告文档里是否至少有一句可显示的歌词（空行/空白不算）。
func dioHasText(lines []LyricLine) bool {
	for _, line := range lines {
		if strings.TrimSpace(line.Text) != "" {
			return true
		}
	}
	return false
}

// dioLayoutText 计算当前可见的歌词字块（含翻译/音译）。cur<0 表示前奏：
// 第一句仍显示但压暗，不当成当前句。
func dioLayoutText(lines []LyricLine, cur int, frac float32, w, h float32, seed uint64,
	q dioQuality, cam dioCamera, measure dioMeasure) []dioTextPlane {
	if len(lines) == 0 || w <= 0 || h <= 0 || measure == nil {
		return nil
	}
	anchor := cur
	active := true
	if anchor < 0 {
		anchor, active = 0, false
	}
	if anchor >= len(lines) {
		anchor, active = len(lines)-1, false
	}
	behind, ahead := dioWindowFor(q)
	start := max(0, anchor-behind)
	end := min(len(lines), anchor+ahead+1)
	base := min(h*0.086, w*0.056)
	base = min(max(base, 20), 64)
	if !active {
		frac = 0
	}
	planes := make([]dioTextPlane, 0, end-start+3)
	var prevBottom float32
	hasPrev := false
	futureMinTop := float32(-math.MaxFloat32)
	for i := start; i < end; i++ {
		line := lines[i]
		text := strings.TrimSpace(line.Text)
		if text == "" {
			continue
		}
		offset := float32(i) - (float32(anchor) + frac)
		if !active {
			offset = float32(i - anchor)
		}
		pt := dioStagePoint(offset, seed)
		proj := dioProject(cam, pt, w, h)
		if !proj.Visible {
			continue
		}
		stageScale := dioSmoothstep(0, 1, 0.5+0.5*float32(math.Sin(float64(float32(i)*0.73+float32(seed%977)/977*6.2831853))))
		font := base * (dioStageRadius / max(proj.Depth, 0.001)) * (0.94 + 0.12*stageScale)
		if i == anchor && active {
			font *= 1.06
		}
		font = dioSnapFont(max(font, dioTextMinFont))
		tw, _ := measure(text, font, 700)
		maxW := dioTextMaxWidthAt(proj.X, w)
		for pass := 0; pass < 2 && tw > maxW && tw > 0; pass++ {
			font = dioSnapFont(max(dioTextMinFont, font*maxW/tw))
			tw, _ = measure(text, font, 700)
		}
		op := dioLineOpacity(i - anchor)
		if !active {
			op = 0.55
			if i > anchor {
				op = 0.20
			}
		}
		op *= dioDepthLife(proj.Depth)
		if op <= 0.01 {
			continue
		}
		roll := float32(math.Sin(float64(float32(i)*0.71+float32(seed%991)/991*6.2831853))) *
			1.4 * (1 + 0.35*float32(math.Abs(float64(offset))))
		rows := []string{text}
		if tw > maxW {
			rows = dioTextRows(text, font, maxW, measure)
		}
		if len(rows) == 0 {
			continue
		}
		rowWidths := make([]float32, len(rows))
		rowHeights := make([]float32, len(rows))
		blockW, blockH := float32(0), float32(0)
		for j, row := range rows {
			rw, rh := measure(row, font, 700)
			rowWidths[j], rowHeights[j] = rw, rh
			blockW = max(blockW, rw)
			blockH += rh
			if j > 0 {
				blockH += 4
			}
		}
		cx := dioClampTextX(proj.X, blockW, w)
		top := proj.Y - blockH/2
		// 当前句带有译文/音译时，主块布局完成前还不知道完整高度；
		// 先按上一行底边给所有后续行一个统一下移约束，下面再补上
		// 当前句副行底边，确保 Line>anchor 的平面不会压住副行。
		if hasPrev {
			top = max(top, prevBottom+dioTextLineGap)
		}
		if i > anchor && futureMinTop > -math.MaxFloat32/2 {
			top = max(top, futureMinTop)
		}
		if i > anchor && top >= h {
			continue
		}
		var first dioTextPlane
		blockBottom := top
		for j, row := range rows {
			y := top + rowHeights[j]/2
			pl := dioTextPlane{
				Line: i, Kind: dioTextLyric, Text: row,
				X: cx, Y: y, W: rowWidths[j], H: rowHeights[j],
				Font: font, Weight: 700, Opacity: op, Depth: proj.Depth,
				Roll: roll, Active: i == anchor && active, Hit: true,
				Emphasis: i == anchor && active && j == len(rows)-1,
			}
			if j == 0 {
				first = pl
			}
			planes = append(planes, pl)
			blockBottom = y + rowHeights[j]/2
			top = blockBottom + 4
		}
		lineBottom := blockBottom
		if i == anchor && active {
			nextY := blockBottom
			if line.Translation != "" {
				aux, bottom := dioSecondaryPlanes(first, dioTextTranslation, line.Translation, w, maxW, measure, nextY)
				planes = append(planes, aux...)
				nextY = bottom
			}
			if line.Romanization != "" {
				aux, bottom := dioSecondaryPlanes(first, dioTextRomanization, line.Romanization, w, maxW, measure, nextY)
				planes = append(planes, aux...)
				nextY = bottom
			}
			lineBottom = nextY
		}
		if i == anchor {
			futureMinTop = lineBottom + dioTextLineGap
		} else if i > anchor {
			futureMinTop = max(futureMinTop, lineBottom+dioTextLineGap)
		}
		prevBottom = lineBottom
		hasPrev = true
	}
	return planes
}

// dioTextRows 在极小窗口里把超长句切成多行字块（仍属于同一句，点击任一行
// 都命中该句），避免字号被压到不可读或文字横向溢出。
func dioTextRows(text string, font, maxW float32, measure dioMeasure) []string {
	if maxW <= 0 {
		return []string{text}
	}
	if w, _ := measure(text, font, 700); w <= maxW {
		return []string{text}
	}
	runes := []rune(text)
	var rows []string
	for start := 0; start < len(runes); {
		best := start + 1
		for end := start + 1; end <= len(runes); end++ {
			w, _ := measure(string(runes[start:end]), font, 700)
			if w > maxW && end > start+1 {
				break
			}
			best = end
		}
		if best < len(runes) {
			for j := best; j > start+1; j-- {
				if runes[j-1] == ' ' || runes[j-1] == '\t' {
					best = j
					break
				}
			}
		}
		rows = append(rows, strings.TrimSpace(string(runes[start:best])))
		start = best
	}
	return rows
}

// dioSecondaryPlanes 排译文/音译副行：与主句共用同一安全宽度 maxW；超宽时
// 同样换行，整块按主句中心收进窗口。
func dioSecondaryPlanes(main dioTextPlane, kind dioTextKind, text string, w, maxW float32,
	measure dioMeasure, fromY float32) ([]dioTextPlane, float32) {
	size := dioSnapFont(max(12, min(main.Font*0.42, 22)))
	tw, _ := measure(text, size, 500)
	for pass := 0; pass < 2 && tw > maxW && tw > 0; pass++ {
		size = dioSnapFont(max(10, size*maxW/tw))
		tw, _ = measure(text, size, 500)
	}
	rows := []string{text}
	if tw > maxW {
		rows = dioTextRows(text, size, maxW, measure)
	}
	if len(rows) == 0 {
		return nil, fromY
	}
	rowWidths := make([]float32, len(rows))
	rowHeights := make([]float32, len(rows))
	blockW, blockH := float32(0), float32(0)
	for i, row := range rows {
		rw, rh := measure(row, size, 500)
		rowWidths[i], rowHeights[i] = rw, rh
		blockW = max(blockW, rw)
		blockH += rh
		if i > 0 {
			blockH += 4
		}
	}
	cx := dioClampTextX(main.X, blockW, w)
	out := make([]dioTextPlane, 0, len(rows))
	top := fromY + 8
	for i, row := range rows {
		y := top + rowHeights[i]/2
		out = append(out, dioTextPlane{
			Line: main.Line, Kind: kind, Text: row,
			X: cx, Y: y, W: rowWidths[i], H: rowHeights[i],
			Font: size, Weight: 500, Opacity: main.Opacity * 0.62,
			Depth: main.Depth, Roll: main.Roll, Hit: true,
		})
		top = y + rowHeights[i]/2 + 4
	}
	return out, fromY + 8 + blockH
}

// dioHitLine 返回命中的歌词行：按深度从近到远找，重叠时离镜头最近的赢。
func dioHitLine(planes []dioTextPlane, x, y float32) int {
	best, bestDepth := -1, float32(math.MaxFloat32)
	for _, pl := range planes {
		if !pl.Hit || !pl.rect().contains(x, y) {
			continue
		}
		if pl.Depth < bestDepth {
			best, bestDepth = pl.Line, pl.Depth
		}
	}
	return best
}

// dioLineFrac 返回当前行到下一行的进度（0..1），用于字块沿廊道平滑后移。
func dioLineFrac(lines []LyricLine, cur int, pos time.Duration) float32 {
	if cur < 0 || cur >= len(lines) || cur+1 >= len(lines) {
		return 0
	}
	a, b := lines[cur].At, lines[cur+1].At
	if b <= a {
		return 0
	}
	return dioClamp01(float32(pos-a) / float32(b-a))
}

// ---- 确定性随机与点云基元 ---------------------------------------------------

type dioRand struct{ state uint64 }

func newDioRand(seed uint64) *dioRand {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &dioRand{state: seed}
}

func (r *dioRand) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *dioRand) unit() float32 {
	return float32(r.next()>>40) / float32(uint64(1)<<24)
}

func (r *dioRand) rangeF(lo, hi float32) float32 { return lo + (hi-lo)*r.unit() }

type dioFormationKind uint8

const (
	dioFormSphere dioFormationKind = iota
	dioFormRing
	dioFormColumn
	dioFormScatter
)

type dioParticle struct {
	X, Y, Z   float32 // 基元内归一化局部坐标；尘埃为世界坐标
	Size      float32 // 世界直径
	Phase     float32
	ColorSlot uint8
}

type dioFormation struct {
	Kind       dioFormationKind
	Center     dioVec3
	Radius     float32
	StretchY   float32
	Spin       float32
	DriftPhase float32
	ColorSlot  uint8
	Points     []dioParticle
}

type dioScene struct {
	Formations []dioFormation
	Dust       []dioParticle
}

const (
	dioSceneDepth      = 34.0
	dioSceneDustNear   = 2.0
	dioTravelPerSecond = 0.55
)

// dioBuildScene 生成一首歌的确定性点云布景：4 类基元轮换，中心/大小/旋转相位都
// 由 seed 决定，同一首歌每次重建完全一致。
func dioBuildScene(seed uint64, q dioQuality) dioScene {
	var scene dioScene
	if q.Formations <= 0 {
		q.Formations = 1
	}
	if q.FormationPoints < q.Formations*8 {
		q.FormationPoints = q.Formations * 8
	}
	rng := newDioRand(seed ^ 0x51ed270b3d5a1f77)
	per := q.FormationPoints / q.Formations
	extra := q.FormationPoints - per*q.Formations
	for i := 0; i < q.Formations; i++ {
		kind := dioFormationKind(i % 4)
		stretch := float32(1)
		if kind == dioFormColumn {
			stretch = 1.3 + rng.unit()*1.3
		}
		count := per
		if extra > 0 {
			count++
			extra--
		}
		center := dioVec3{
			X: rng.rangeF(-5.2, 5.2),
			Y: dioFormationY(rng, i),
			Z: 4.2 + rng.unit()*24,
		}
		radius := 0.55 + rng.unit()*1.05
		spin := 0.08 + rng.unit()*0.16
		if kind == dioFormSphere || kind == dioFormScatter {
			spin *= 0.45
		}
		scene.Formations = append(scene.Formations, dioFormation{
			Kind: kind, Center: center, Radius: radius, StretchY: stretch,
			Spin: spin, DriftPhase: rng.unit() * 6.2831853,
			ColorSlot: uint8(i % 2), Points: dioFormationPoints(kind, count, rng),
		})
	}
	for i := 0; i < q.Dust; i++ {
		scene.Dust = append(scene.Dust, dioParticle{
			X: rng.rangeF(-8, 8), Y: rng.rangeF(-5, 5),
			Z:    dioSceneDustNear + rng.unit()*32,
			Size: 0.016 + rng.unit()*0.028, Phase: rng.unit() * 6.2831853,
			ColorSlot: uint8(i % 2),
		})
	}
	return scene
}

func dioFormationY(rng *dioRand, i int) float32 {
	// 上下交替，避开正中间的字幕带。
	if i%2 == 0 {
		return rng.rangeF(1.1, 3.6)
	}
	return -rng.rangeF(1.1, 3.1)
}

func dioFormationPoints(kind dioFormationKind, count int, rng *dioRand) []dioParticle {
	if count < 1 {
		return nil
	}
	out := make([]dioParticle, 0, count)
	switch kind {
	case dioFormSphere:
		const golden = 2.39996323
		for i := 0; i < count; i++ {
			t := (float32(i) + 0.5) / float32(count)
			y := 1 - 2*t
			rr := float32(math.Sqrt(float64(max(0, 1-y*y))))
			a := float32(i) * golden
			s, c := dioSinCos(float64(a))
			out = append(out, dioParticle{
				X: c * rr, Y: y, Z: s * rr,
				Size:      0.030 + rng.unit()*0.028,
				Phase:     rng.unit() * 6.2831853,
				ColorSlot: uint8(i % 2),
			})
		}
	case dioFormRing:
		for i := 0; i < count; i++ {
			a := float32(i) / float32(count) * 6.2831853
			sa, ca := dioSinCos(float64(a))
			tube := rng.unit() * 0.14
			out = append(out, dioParticle{
				X: ca * (1 + tube), Y: (rng.unit() - 0.5) * 0.12, Z: sa * (1 + tube),
				Size:      0.030 + rng.unit()*0.026,
				Phase:     rng.unit() * 6.2831853,
				ColorSlot: uint8(i % 2),
			})
		}
	case dioFormColumn:
		for i := 0; i < count; i++ {
			a := float32(i) / float32(count) * 6.2831853
			s, c := dioSinCos(float64(a))
			y := float32(i%17)/16*2 - 1
			out = append(out, dioParticle{
				X: c, Y: y, Z: s,
				Size:      0.030 + rng.unit()*0.026,
				Phase:     rng.unit() * 6.2831853,
				ColorSlot: uint8(i % 2),
			})
		}
	default: // scatter
		for i := 0; i < count; i++ {
			out = append(out, dioParticle{
				X: rng.rangeF(-1, 1), Y: rng.rangeF(-1, 1), Z: rng.rangeF(-1, 1),
				Size:      0.024 + rng.unit()*0.030,
				Phase:     rng.unit() * 6.2831853,
				ColorSlot: uint8(i % 2),
			})
		}
	}
	return out
}

// dioWrapTravel 把固定的世界 z 映射到相机前循环的深度窗口：镜头前行时点云从
// 远处流过来，再在身后回收，不会越跑越空。
func dioWrapTravel(z, travel, span, near float32) float32 {
	if span <= 0 {
		return z
	}
	v := float32(math.Mod(float64(z-near-travel), float64(span)))
	if v < 0 {
		v += span
	}
	return near + v
}

// dioRotateY 把基元局部坐标绕 Y 轴转 a 弧度（点云缓慢自转）。
func dioRotateY(x, z, a float32) (float32, float32) {
	s, c := dioSinCos(float64(a))
	return x*c - z*s, x*s + z*c
}

func dioScenePointCount(sc dioScene) int {
	n := len(sc.Dust)
	for _, f := range sc.Formations {
		n += len(f.Points)
	}
	return n
}

// ---- 稳定 ID -----------------------------------------------------------------

// dioSongSeed 由歌曲 ID 与首句歌词派生：换歌换布景，暂停/跳转不会重新随机。
func dioSongSeed(id string, doc *LyricDoc) uint64 {
	h := dioHashString(id)
	if doc != nil && len(doc.Lines) > 0 {
		h ^= dioHashString(doc.Lines[0].Text) << 1
	}
	if h == 0 {
		h = 1
	}
	return h
}

func dioHashString(s string) uint64 {
	const off = 1469598103934665603
	const prime = 1099511628211
	h := uint64(off)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime
	}
	return h
}

// ---- 文本测量缓存 -----------------------------------------------------------

type dioTextSize struct{ W, H float32 }

type dioTextKey struct {
	Text   string
	Size   float32
	Weight int
}

// dioTextCache 把逐帧变化的字号测量挡住：同一句/同一字号只向 MyGo 文本系统
// 量一次。歌词是有限集合，缓存到 600 条后整体清空，避免长会话无界增长。
type dioTextCache struct {
	m map[dioTextKey]dioTextSize
}

func (c *dioTextCache) measure(fn func(text string, size float32, weight int) (w, h float32),
	text string, size float32, weight int) (float32, float32) {
	key := dioTextKey{Text: text, Size: size, Weight: weight}
	if c.m != nil {
		if v, ok := c.m[key]; ok {
			return v.W, v.H
		}
	}
	w, h := fn(text, size, weight)
	if c.m == nil {
		c.m = make(map[dioTextKey]dioTextSize)
	}
	if len(c.m) >= 600 {
		clear(c.m)
	}
	c.m[key] = dioTextSize{W: w, H: h}
	return w, h
}

func (c *dioTextCache) clear() { c.m = nil }
