package ui

// 「浮名」播放页皮肤（Folia 0.8.6 fume 移植）的纯布局、镜头与几何背景。
//
// 这里不依赖 ui.Context，也不碰绘制：把整首歌排成一篇多栏「文章」（hero/body
// 两种字块、确定性错落），给出镜头目标、背景几何与命中测试。测量通过
// fumeMeasure 回调注入，生产端用 MyGo 的 Context.MeasureText，单测用估算器。
// 所有函数都是确定性的：同一歌词 + 同一视口得到同一布局。

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// 浮名的排版常量：字号与文章纸张按 Folia 的密度公式缩放后限幅。
const (
	fumeBodyMinFont     = 13
	fumeBodyMaxFont     = 27
	fumeHeroMinFont     = 24
	fumeHeroMaxFont     = 38
	fumePaperMaxWidth   = 2400
	fumeMaxArticleLines = 512
)

// fumeMeasure 返回 text 在给定字号/宽度/字重下的排版高度（DIP）。
type fumeMeasure func(text string, size, width float32, weight int) float32

// fumePaper 是文章纸张在世界坐标里的四边。
type fumePaper struct {
	Left, Top, Right, Bottom float32
}

// fumeBlock 是文章里的一块歌词文字；Line 保留原始行以便逐字着色与点击定位。
type fumeBlock struct {
	Source     int
	Line       LyricLine
	Next       time.Duration
	Hero       bool
	X, Y, W, H float32
	PadX, PadY float32
	Font       float32
	TextW      float32
	TextH      float32
	TransFont  float32
	TransH     float32
	RomanFont  float32
	RomanH     float32
	Depth      float32
}

// fumeArticle 是一首歌的整篇排版。
type fumeArticle struct {
	Width, Height float32
	Paper         fumePaper
	Columns       int
	Blocks        []fumeBlock
	Order         []int // 按 Depth 从远到近的绘制顺序
	BySource      map[int]int
	Rank          map[int]int // source → 1-based 可见行序号（按时间）
	InputLines    int         // 截断前的非空行数
	Limited       bool        // 是否因 fumeMaxArticleLines 截断
}

// fumeBackdropShape 是一枚几何背景元素。Kind：0 环、1 方、2 十字、3 星。
type fumeBackdropShape struct {
	Kind     int
	X, Y     float32
	Size     float32
	Rotation float32
	Speed    float32
	Opacity  float32
	Depth    float32
	Accent   bool
}

// fumeBackdrop 是背景几何的确定性场景。
type fumeBackdrop struct {
	Width, Height float32
	Shapes        []fumeBackdropShape
}

// fumeCameraTarget 是镜头要看的文章世界坐标与缩放。
type fumeCameraTarget struct {
	X, Y, Scale float32
}

// fumeCameraState 是每 Shell 一份的镜头状态；Step 只改这几个标量，不分配。
type fumeCameraState struct {
	X, Y, Scale float32
	Init        bool
	Last        time.Time
}

// target 把状态转成只读镜头目标。
func (st fumeCameraState) target() fumeCameraTarget {
	return fumeCameraTarget{X: st.X, Y: st.Y, Scale: st.Scale}
}

// fumeEntry 是待排版的一行；Order 是确定性错落排序键。
type fumeEntry struct {
	source int
	line   LyricLine
	order  float32
}

// fumeHashString 是 FNV-1a 32 位哈希，给几何/错落提供稳定种子。
func fumeHashString(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

// fumeSeeded 返回 0..1 的稳定伪随机值。
func fumeSeeded(seed string) float32 {
	return float32(fumeHashString(seed)%10000) / 10000
}

// fumeRuneCount 是去掉首尾空白后的字数。
func fumeRuneCount(s string) int {
	return utf8.RuneCountInString(strings.TrimSpace(s))
}

// fumeNaturalHero 判断一行是否自然成为 hero 块（对应 Folia 的短句/副歌
// 大字规则；本仓库歌词没有 isChorus，改用长度 + 位置 + 稳定抖动）。
func fumeNaturalHero(line LyricLine, index, total int) bool {
	n := fumeRuneCount(line.Text)
	if n == 0 {
		return false
	}
	if n < 4 || n > 28 {
		return false
	}
	centered := math.Abs(float64(index)-float64(total)/2) / float64(max(total, 1))
	if centered >= 0.72 {
		return false
	}
	jitter := fumeSeeded("fume-hero:" + strconv.Itoa(index) + ":" + line.Text)
	return (index+1)%6 == 0 || jitter > 0.965
}

// fumeHeroSet 选 hero 行；没有任何自然 hero 时补一个最合适的（居中、长度
// 舒适、最短兜底），保证文章至少有一块大字。
func fumeHeroSet(entries []fumeEntry) map[int]bool {
	out := make(map[int]bool)
	for i, e := range entries {
		if fumeNaturalHero(e.line, i, len(entries)) {
			out[e.source] = true
		}
	}
	if len(out) > 0 {
		return out
	}
	best, bestScore := -1, -1.0
	for i, e := range entries {
		n := fumeRuneCount(e.line.Text)
		if n < 4 || n > 36 {
			continue
		}
		centered := 1 - math.Abs(float64(i)-float64(len(entries))/2)/float64(max(len(entries), 1))
		lengthScore := 1.0
		switch {
		case n >= 6 && n <= 22:
		case n <= 28:
			lengthScore = 0.72
		default:
			lengthScore = 0.36
		}
		score := centered*0.62 + lengthScore*0.34 + float64(fumeSeeded("fume-fallback:"+strconv.Itoa(i)+":"+e.line.Text))*0.04
		if score > bestScore {
			bestScore, best = score, i
		}
	}
	if best < 0 {
		shortest := math.MaxInt
		for i, e := range entries {
			if n := fumeRuneCount(e.line.Text); n > 0 && n < shortest {
				shortest, best = n, i
			}
		}
	}
	if best >= 0 {
		out[entries[best].source] = true
	}
	return out
}

// fumePlacementOrder 按稳定哈希打乱排版顺序，让纸张像被排过版，而不是
// 每栏严格按时间堆叠；时间轴与高亮仍用 Source。
func fumePlacementOrder(entries []fumeEntry, seed string) []fumeEntry {
	out := make([]fumeEntry, len(entries))
	copy(out, entries)
	for i := range out {
		out[i].order = fumeSeeded(seed + ":place:" + strconv.Itoa(out[i].source) + ":" + out[i].line.Text)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].order != out[j].order {
			return out[i].order < out[j].order
		}
		return out[i].source < out[j].source
	})
	return out
}

// fumeDensityScale 按总行数调字号密度：短歌放大填满纸张，长歌缩小。
func fumeDensityScale(lines int) float32 {
	return clampF32(float32(math.Sqrt(26.0/float64(max(lines, 1)))), 0.85, 1.35)
}

// fumeChooseFont 对应 Folia 的 chooseFontPx：按字数 + 词数的密度开方，
// hero 比 body 更大，最后夹在可读区间。
func fumeChooseFont(text string, width float32, hero bool, densityScale float32) float32 {
	n := float32(fumeRuneCount(text))
	words := float32(len(strings.Fields(text)))
	density := max(n+words*1.4, 1)
	if hero {
		base := width / max(float32(math.Sqrt(float64(density)))*1.5, 4.5)
		return clampF32(base*densityScale, fumeHeroMinFont, fumeHeroMaxFont)
	}
	base := width / max(float32(math.Sqrt(float64(density)))*2.25, 7)
	return clampF32(base*densityScale, fumeBodyMinFont, fumeBodyMaxFont)
}

// fumeBlockGap 是同一栏里两块之间的留白。
func fumeBlockGap(font float32, hero bool) float32 {
	if hero {
		return max(float32(18), font*0.45)
	}
	return max(float32(10), font*0.55)
}

// fumeBuildArticle 把整首歌排成多栏文章。narrow（窄窗）退化为单栏纵向。
func fumeBuildArticle(lines []LyricLine, w, h float32, measure fumeMeasure, seed string) fumeArticle {
	if w <= 0 || h <= 0 {
		return fumeArticle{Width: max(w, 1), Height: max(h, 1)}
	}
	if measure == nil {
		measure = func(_ string, size, _ float32, _ int) float32 { return size * 1.3 }
	}
	entries := make([]fumeEntry, 0, len(lines))
	for i, line := range lines {
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		entries = append(entries, fumeEntry{source: i, line: line})
	}
	if len(entries) == 0 {
		return fumeArticle{Width: max(w, 1), Height: max(h, 1)}
	}
	inputLines := len(entries)
	limited := inputLines > fumeMaxArticleLines
	// 极端长歌词（整轨朗读、串烧）不把整篇无限铺开：保留前 512 行，
	// 避免一次布局生成上千块与失控的纸张高度。
	if limited {
		entries = entries[:fumeMaxArticleLines]
	}
	// 每行到下一非空行的间隔只从后往前扫一遍，避免逐块向前查找的 O(n²)。
	nextAt := make([]time.Duration, len(lines))
	next := time.Duration(-1)
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i].Text) == "" {
			continue
		}
		if next < 0 {
			nextAt[i] = lines[i].At + 4*time.Second
		} else {
			nextAt[i] = next
		}
		next = lines[i].At
	}

	narrow := w < 720
	var paperW, gap, margin float32
	columns := 1
	if narrow {
		margin = max(float32(14), w*0.035)
		paperW = max(float32(240), w-2*margin)
		gap = 0
	} else {
		paperW = clampF32(max(w*1.75, w+420), 960, fumePaperMaxWidth)
		switch {
		case w >= 1000 && paperW >= 1120:
			columns = 4
		case paperW >= 760:
			columns = 3
		default:
			columns = 2
		}
		gap = clampF32(paperW*0.009, 8, 18)
		margin = max(w*0.55, 260)
	}
	vMargin := max(h*0.82, 200)
	colW := (paperW - gap*float32(columns-1)) / float32(columns)
	density := fumeDensityScale(len(entries))
	heroes := fumeHeroSet(entries)
	ordered := fumePlacementOrder(entries, seed)
	heights := make([]float32, columns)
	for i := range heights {
		heights[i] = vMargin
	}

	blocks := make([]fumeBlock, 0, len(entries))
	bodyTie := 0
	for _, entry := range ordered {
		line := entry.line
		hero := heroes[entry.source]
		span := 1
		if hero && columns > 1 {
			span = min(2, columns)
		}
		var blockW float32
		switch {
		case narrow && hero:
			blockW = paperW
		case narrow:
			blockW = paperW * 0.88
		case hero:
			blockW = colW*float32(span) + gap*float32(span-1)
		default:
			// 正文块留出 8 DIP 的栏内边距，错落缩进也不会越出纸张。
			blockW = max(float32(80), colW-16)
		}
		padX := max(float32(12), blockW*0.04)
		padY := float32(12)
		if hero {
			padX, padY = max(float32(18), blockW*0.03), 18
		}
		innerW := max(float32(60), blockW-2*padX)
		font := fumeChooseFont(line.Text, innerW, hero, density)
		if narrow {
			// 窄窗里相邻大字块太抢眼会压住当前句：把字号收一档，但仍保持层叠。
			if hero && font > 32 {
				font = 32
			} else if !hero && font > 30 {
				font = 30
			}
		}
		weight := 500
		if hero {
			weight = 800
		}
		textW := float32(0)
		textH := measure(line.Text, font, innerW, weight)
		maxTextH := max(float32(140), h*0.62)
		for tries := 0; tries < 7 && textH > maxTextH && font > fumeBodyMinFont; tries++ {
			font *= 0.88
			textH = measure(line.Text, font, innerW, weight)
		}
		if textW <= 0 {
			textW = min(innerW, float32(fumeRuneCount(line.Text))*font*0.92)
		}
		transFont := clampF32(font*0.42, CaptionSize, 19)
		transH := float32(0)
		if strings.TrimSpace(line.Translation) != "" {
			transH = measure(line.Translation, transFont, innerW, 500)
		}
		romanFont := max(CaptionSize, transFont-1)
		romanH := float32(0)
		if strings.TrimSpace(line.Romanization) != "" {
			romanH = measure(line.Romanization, romanFont, innerW, 500)
		}
		blockH := 2*padY + textH
		if transH > 0 {
			blockH += max(float32(4), font*0.16) + transH
		}
		if romanH > 0 {
			blockH += 3 + romanH
		}
		depth := 0.15 + 0.85*fumeSeeded(seed+":depth:"+strconv.Itoa(entry.source))

		var x, y float32
		if narrow {
			if hero {
				x = margin + (paperW-blockW)/2
			} else {
				shift := fumeSeeded(seed + ":narrow:" + strconv.Itoa(entry.source))
				x = margin + (paperW-blockW)*(0.25+0.5*shift)
			}
			y = heights[0]
			heights[0] = y + blockH + fumeBlockGap(font, hero)
		} else if hero {
			start := 0
			if span > 1 {
				bestHeight := float32(math.Inf(1))
				for candidate := 0; candidate <= columns-span; candidate++ {
					covered := float32(0)
					for i := candidate; i < candidate+span; i++ {
						covered = max(covered, heights[i])
					}
					if covered < bestHeight {
						bestHeight, start = covered, candidate
					}
				}
				y = bestHeight
			} else {
				y = heights[0]
			}
			x = margin + float32(start)*(colW+gap)
			for i := start; i < start+span; i++ {
				heights[i] = y + blockH + fumeBlockGap(font, hero)
			}
		} else {
			target := 0
			bestHeight := heights[0]
			tied := []int{0}
			for i := 1; i < columns; i++ {
				if heights[i] < bestHeight {
					bestHeight, tied = heights[i], []int{i}
				} else if heights[i] == bestHeight {
					tied = append(tied, i)
				}
			}
			target = tied[bodyTie%len(tied)]
			bodyTie++
			y = heights[target]
			indent := (fumeSeeded(seed+":indent:"+strconv.Itoa(entry.source)) - 0.5) * min(float32(8), gap*0.5)
			x = margin + float32(target)*(colW+gap) + (colW-blockW)/2 + indent
			heights[target] = y + blockH + fumeBlockGap(font, hero)
		}

		blocks = append(blocks, fumeBlock{
			Source: entry.source, Line: line, Next: nextAt[entry.source], Hero: hero,
			X: x, Y: y, W: blockW, H: blockH, PadX: padX, PadY: padY,
			Font: font, TextW: textW, TextH: textH,
			TransFont: transFont, TransH: transH, RomanFont: romanFont, RomanH: romanH, Depth: depth,
		})
	}

	articleH := float32(0)
	for _, height := range heights {
		articleH = max(articleH, height)
	}
	articleH += vMargin
	paper := fumePaper{
		Left: margin, Top: vMargin,
		Right:  margin + paperW,
		Bottom: max(articleH-vMargin, vMargin),
	}
	order := make([]int, len(blocks))
	bySource := make(map[int]int, len(blocks))
	for i := range blocks {
		order[i] = i
		bySource[blocks[i].Source] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		return blocks[order[i]].Depth < blocks[order[j]].Depth
	})
	chrono := make([]int, len(blocks))
	for i := range chrono {
		chrono[i] = i
	}
	sort.SliceStable(chrono, func(i, j int) bool {
		return blocks[chrono[i]].Source < blocks[chrono[j]].Source
	})
	rank := make(map[int]int, len(blocks))
	for i, bi := range chrono {
		rank[blocks[bi].Source] = i + 1
	}
	return fumeArticle{
		Width: paperW + 2*margin, Height: articleH,
		Paper: paper, Columns: columns,
		Blocks: blocks, Order: order, BySource: bySource, Rank: rank,
		InputLines: inputLines, Limited: limited,
	}
}

// fumeNearestBlock 返回与 source 最近的一块（空行被过滤后使用）。
func fumeNearestBlock(a *fumeArticle, source int) int {
	if a == nil || len(a.Blocks) == 0 {
		return -1
	}
	if i, ok := a.BySource[source]; ok {
		return i
	}
	best, bestDist := 0, math.MaxInt
	for i := range a.Blocks {
		d := a.Blocks[i].Source - source
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist, best = d, i
		}
	}
	return best
}

// fumeLineProgress 返回当前句唱到几成：有逐字用逐字字数，没有则按行时长。
func fumeLineProgress(b *fumeBlock, pos time.Duration) float32 {
	line := b.Line
	if pos <= line.At {
		return 0
	}
	if len(line.Words) > 0 {
		total, sung := 0, 0
		for _, word := range line.Words {
			n := utf8.RuneCountInString(word.Text)
			total += n
			if word.At <= pos {
				sung += n
			}
		}
		if total > 0 {
			return clamp01(float32(sung) / float32(total))
		}
	}
	span := b.Next - line.At
	if span <= 0 {
		return 1
	}
	return clamp01(float32(pos-line.At) / float32(span))
}

// fumeCameraTargetFor 计算镜头目标：跟着当前块内的阅读位置横扫，缩放让
// 当前块的字高接近视口的 10.5%（Folia 的 resolveCameraScaleForBlock），
// 同时保证整块不超出视口太多。
func fumeCameraTargetFor(a *fumeArticle, source int, pos time.Duration, w, h float32) fumeCameraTarget {
	if a == nil || len(a.Blocks) == 0 || w <= 0 || h <= 0 {
		return fumeCameraTarget{X: max(w, 1) / 2, Y: max(h, 1) / 2, Scale: 1}
	}
	bi := fumeNearestBlock(a, source)
	if bi < 0 {
		return fumeCameraTarget{X: a.Width / 2, Y: a.Height / 2, Scale: 1}
	}
	b := &a.Blocks[bi]
	progress := fumeLineProgress(b, pos)
	textW := max(b.TextW, 1)
	x := b.X + b.PadX + textW*(0.28+0.44*progress)
	y := b.Y + b.H*0.5
	targetLine := clampF32(min(w, h)*0.105, 58, 110)
	scale := clampF32(targetLine/max(b.Font, 1), 0.62, 1.9)
	if b.W > 0 {
		scale = min(scale, w*0.62/b.W)
	}
	if b.H > 0 {
		scale = min(scale, h*0.84/b.H)
	}
	scale = max(scale, 0.5)
	// 镜头目标通常落在当前句的阅读位置上；块本身必须完整留在视口内，
	// 否则当前句的放大卡片会从一侧被裁掉。先把镜头夹到能让整块放下的
	// 范围，再按文章边界收一次。
	margin := min(float32(20), w*0.03)
	if b.W*scale < w-2*margin {
		halfWorld := (w/2 - margin) / scale
		x = clampF32(x, b.X+b.W-halfWorld, b.X+halfWorld)
	}
	if b.H*scale < h-2*margin {
		halfWorld := (h/2 - margin) / scale
		y = clampF32(y, b.Y+b.H-halfWorld, b.Y+halfWorld)
	}
	return fumeClampCamera(a, fumeCameraTarget{X: x, Y: y, Scale: scale}, w, h)
}

// fumeActiveCardFits 报告当前块本体（未放大）是否完整落在视口内。镜头
// 在句子之间移动的中间帧里可能还没把新块带进来，此时不画抽卡底板，
// 避免一张被视口切掉的大白卡。
func fumeActiveCardFits(b *fumeBlock, cam fumeCameraTarget, viewW, viewH float32) bool {
	if b == nil || b.W <= 0 || b.H <= 0 || cam.Scale <= 0 || viewW <= 0 || viewH <= 0 {
		return false
	}
	cx := viewW/2 + (b.X+b.W/2-cam.X)*cam.Scale
	cy := viewH/2 + (b.Y+b.H/2-cam.Y)*cam.Scale
	halfW := b.W * cam.Scale / 2
	halfH := b.H * cam.Scale / 2
	return cx-halfW >= -0.5 && cx+halfW <= viewW+0.5 &&
		cy-halfH >= -0.5 && cy+halfH <= viewH+0.5
}

// fumeActiveBlockExtra 返回当前块作为「抽出的卡片」额外放大的倍数。上限
// 同时受视口四边到块中心的距离约束，保证放大后的卡片不会被裁掉；空间
// 不够时退回 1（不放大）。
func fumeActiveBlockExtra(b *fumeBlock, cam fumeCameraTarget, viewW, viewH float32) float32 {
	if b == nil || b.W <= 0 || b.H <= 0 || cam.Scale <= 0 || viewW <= 0 || viewH <= 0 {
		return 1
	}
	extra := float32(1.45)
	if b.Hero {
		extra = 1.16
	}
	screenW := b.W * cam.Scale
	screenH := b.H * cam.Scale
	cx := viewW/2 + (b.X+b.W/2-cam.X)*cam.Scale
	cy := viewH/2 + (b.Y+b.H/2-cam.Y)*cam.Scale
	roomX := min(max(cx, 0), max(viewW-cx, 0))
	roomY := min(max(cy, 0), max(viewH-cy, 0))
	if screenW > 0 {
		extra = min(extra, 2*roomX/screenW)
	}
	if screenH > 0 {
		extra = min(extra, 2*roomY/screenH)
	}
	if extra < 1.02 {
		return 1
	}
	return extra
}

// fumeClampCamera 把镜头收在文章内，避免文章外的空白进入画面。
func fumeClampCamera(a *fumeArticle, target fumeCameraTarget, w, h float32) fumeCameraTarget {
	if a == nil || target.Scale <= 0 || w <= 0 || h <= 0 {
		return target
	}
	halfW := w / (2 * target.Scale)
	halfH := h / (2 * target.Scale)
	if a.Width <= 2*halfW {
		target.X = a.Width / 2
	} else {
		target.X = clampF32(target.X, halfW*0.55, a.Width-halfW*0.55)
	}
	if a.Height <= 2*halfH {
		target.Y = a.Height / 2
	} else {
		target.Y = clampF32(target.Y, halfH*0.55, a.Height-halfH*0.55)
	}
	return target
}

// fumeStepCamera 把镜头向目标推进一帧；dt 秒。still（减少动态）时直接落位。
// 返回是否还需要下一帧。
func fumeStepCamera(st *fumeCameraState, target fumeCameraTarget, dt float32, still bool) bool {
	if !st.Init || still || dt <= 0 {
		moving := npAbs32(st.X-target.X) > 0.2 || npAbs32(st.Y-target.Y) > 0.2 ||
			npAbs32(st.Scale-target.Scale) > 0.0005
		st.X, st.Y, st.Scale, st.Init = target.X, target.Y, target.Scale, true
		return moving && !still && dt > 0
	}
	k := 1 - float32(math.Exp(-float64(dt)*8.5))
	st.X += (target.X - st.X) * k
	st.Y += (target.Y - st.Y) * k
	st.Scale += (target.Scale - st.Scale) * k
	return npAbs32(st.X-target.X) > 0.3 || npAbs32(st.Y-target.Y) > 0.3 ||
		npAbs32(st.Scale-target.Scale) > 0.001
}

// fumeBlockVisible 报告一块文字是否落在视口（含少量预取）内。
func fumeBlockVisible(b *fumeBlock, cam fumeCameraTarget, w, h float32) bool {
	scale := max(cam.Scale, 0.001)
	sx := w/2 + (b.X-cam.X)*scale
	sy := h/2 + (b.Y-cam.Y)*scale
	const margin = float32(160)
	return sx+b.W*scale > -margin && sx < w+margin && sy+b.H*scale > -margin && sy < h+margin
}

// fumeHitTest 把视口坐标反算到文章世界坐标，返回命中的歌词行号（-1 未命中）。
// 命中多块时取视觉上更靠前（Depth 更大）的一块；当前块按抽卡放大后的
// 实际绘制矩形判断，点到卡片边缘也能命中。
func fumeHitTest(a *fumeArticle, cam fumeCameraTarget, cur int, w, h, x, y float32) int {
	if a == nil || cam.Scale <= 0 || len(a.Blocks) == 0 {
		return -1
	}
	wx := cam.X + (x-w/2)/cam.Scale
	wy := cam.Y + (y-h/2)/cam.Scale
	best, bestDepth := -1, float32(-1)
	for i := range a.Blocks {
		b := &a.Blocks[i]
		left, top := b.X, b.Y
		right, bottom := b.X+b.W, b.Y+b.H
		if b.Source == cur {
			extra := fumeActiveBlockExtra(b, cam, w, h)
			cx, cy := b.X+b.W/2, b.Y+b.H/2
			left, right = cx-b.W*extra/2, cx+b.W*extra/2
			top, bottom = cy-b.H*extra/2, cy+b.H*extra/2
		}
		if wx >= left && wx <= right && wy >= top && wy <= bottom {
			if b.Depth > bestDepth {
				bestDepth, best = b.Depth, b.Source
			}
		}
	}
	return best
}

// fumeBuildBackdrop 在文章纸张周围生成几何线框：环 / 方 / 十字 / 星，
// 位置与透明度由歌曲种子决定，播放时只做缓慢旋转和视差，不改布局。
func fumeBuildBackdrop(worldW, worldH float32, paper fumePaper, seed string) fumeBackdrop {
	if worldW <= 0 || worldH <= 0 {
		return fumeBackdrop{}
	}
	shapes := make([]fumeBackdropShape, 0, 18)
	base := clampF32(min(worldW, worldH)*0.5, 280, 700)
	paperW := max(paper.Right-paper.Left, 1)
	paperH := max(paper.Bottom-paper.Top, 1)
	kinds := []int{0, 1, 2, 0, 1, 2, 0, 1}
	for i, kind := range kinds {
		local := seed + ":bg:" + strconv.Itoa(i)
		size := base * (0.82 + 0.54*fumeSeeded(local+":size"))
		side := int(fumeSeeded(local+":side") * 4)
		if side > 3 {
			side = 3
		}
		x := paper.Left + fumeSeeded(local+":x")*paperW
		y := paper.Top + fumeSeeded(local+":y")*paperH
		switch side {
		case 0:
			x = paper.Left - size*(0.18+0.20*fumeSeeded(local+":overflow"))
		case 1:
			x = paper.Right + size*(0.18+0.20*fumeSeeded(local+":overflow"))
		case 2:
			y = paper.Top - size*(0.18+0.20*fumeSeeded(local+":overflow"))
		default:
			y = paper.Bottom + size*(0.18+0.20*fumeSeeded(local+":overflow"))
		}
		x = clampF32(x, 0, worldW)
		y = clampF32(y, 0, worldH)
		shapes = append(shapes, fumeBackdropShape{
			Kind: kind, X: x, Y: y, Size: size,
			Rotation: (fumeSeeded(local+":rot") - 0.5) * math.Pi * 0.4,
			Speed:    (fumeSeeded(local+":speed") - 0.5) * 0.09,
			Opacity:  0.04 + 0.14*fumeSeeded(local+":opacity"),
			Depth:    fumeSeeded(local + ":depth"),
			Accent:   fumeSeeded(local+":color") > 0.5,
		})
	}
	for i := 0; i < 10; i++ {
		local := seed + ":spark:" + strconv.Itoa(i)
		size := base * (0.10 + 0.14*fumeSeeded(local+":size"))
		x := paper.Left + (0.08+0.84*fumeSeeded(local+":x"))*paperW
		y := paper.Top + (0.08+0.84*fumeSeeded(local+":y"))*paperH
		shapes = append(shapes, fumeBackdropShape{
			Kind: 3, X: clampF32(x, 0, worldW), Y: clampF32(y, 0, worldH), Size: size,
			Rotation: (fumeSeeded(local+":rot") - 0.5) * math.Pi * 2,
			Speed:    (fumeSeeded(local+":speed") - 0.5) * 0.35,
			Opacity:  0.10 + 0.12*fumeSeeded(local+":opacity"),
			Depth:    fumeSeeded(local + ":depth"),
			Accent:   fumeSeeded(local+":color") > 0.35,
		})
	}
	sort.SliceStable(shapes, func(i, j int) bool { return shapes[i].Depth < shapes[j].Depth })
	return fumeBackdrop{Width: worldW, Height: worldH, Shapes: shapes}
}
