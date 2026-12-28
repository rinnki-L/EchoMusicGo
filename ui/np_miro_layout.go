package ui

// 「米偌」播放页皮肤的纯布局与时间线：字符宽度、换行、字号收缩、逐字
// 起笔时间、整页淡入淡出。全部不依赖 ui.Context，便于表驱动单测；绘制与
// 主题色在 np_miro.go。

import (
	"math"
	"strings"
	"time"
	"unicode"
)

// 米偌的排版常量。字符宽度以 em 为单位，换行后再换算成 DIP。
const (
	miroLetterGapEm = 0.055
	miroLineHeight  = 1.34
	miroMinFont     = 10
	miroMaxFont     = 58
	miroGlyphWeight = 600
)

// miroGlyphMetric 是某字体下一个字符的宽度（em），空格也计入。
type miroGlyphMetric struct {
	Ch string
	Em float32
}

// miroPlacedGlyph 是排进行里的一个字符。
type miroPlacedGlyph struct {
	Ch     string
	Index  int
	X      float32 // 相对行首
	W      float32 // 字宽（DIP）
	Jitter float32 // 基线错落（DIP）
	Angle  float32 // 落笔后的轻微旋转（度）
}

// miroRow 是一行排好的字。
type miroRow struct {
	Glyphs []miroPlacedGlyph
	Width  float32
}

// miroLineLayout 是一句歌词的完整排版。
type miroLineLayout struct {
	Size   float32
	Rows   []miroRow
	Width  float32
	Height float32
}

// miroGraphemes 把歌词切成用户可见的字素簇：组合附加符号、变体选择符、
// ZWJ 和肤色修饰符跟随基字符，不会在逐字动画里被拆成独立的“字”。
func miroGraphemes(text string) []string {
	if text == "" {
		return nil
	}
	out := make([]string, 0, len([]rune(text)))
	var b strings.Builder
	joinNext := false
	for _, r := range text {
		if b.Len() == 0 {
			b.WriteRune(r)
			joinNext = r == '\u200d'
			continue
		}
		if joinNext || miroCombiningRune(r) {
			b.WriteRune(r)
			joinNext = r == '\u200d'
			continue
		}
		out = append(out, b.String())
		b.Reset()
		b.WriteRune(r)
		joinNext = r == '\u200d'
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

// miroCombiningRune 是不应单独起笔的附加码位：组合记号、变体选择符、ZWJ
// 与 emoji 肤色修饰符。
func miroCombiningRune(r rune) bool {
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Me, r) {
		return true
	}
	return r == '\u200d' || r >= 0xfe00 && r <= 0xfe0f || r >= 0xe0100 && r <= 0xe01ef ||
		r >= 0x1f3fb && r <= 0x1f3ff
}

// miroAdvance 返回一个字符占的宽度：字宽 + 字距。
func miroAdvance(m miroGlyphMetric, size float32) float32 {
	em := m.Em
	if em <= 0 {
		em = 0.55
	}
	return em*size + size*miroLetterGapEm
}

// miroDisplayText 在空白歌词行没有译文/音译时用「♪」占位，避免暂停在
// 间奏空白行时纸面什么都没有。
func miroDisplayText(line LyricLine) string {
	if strings.TrimSpace(line.Text) != "" {
		return line.Text
	}
	if strings.TrimSpace(line.Translation) != "" || strings.TrimSpace(line.Romanization) != "" {
		return ""
	}
	return "♪"
}

// miroContentBudget 把可用高度分给当前句、上下文和翻译/音译：当前句最多
// 40%，翻译最多 60 DIP，音译最多 32 DIP，保证 1100×720 及更窄窗口里当前句
// 不会被辅助文本挤出可视区。
func miroContentBudget(contentH float32) (currentMaxH, transCap, romCap float32) {
	if contentH <= 0 {
		contentH = 320
	}
	currentMaxH = max(float32(60), contentH*0.40)
	transCap = min(float32(60), contentH*0.15)
	romCap = min(float32(32), contentH*0.10)
	return
}

// miroWrapMetrics 把字符按 maxW 换成若干行。优先在空格后断行，避免把
// 英文单词拆开；单个超长词放不下时按字符硬断。
func miroWrapMetrics(metrics []miroGlyphMetric, maxW, size float32) [][]int {
	if len(metrics) == 0 || maxW <= 0 || size <= 0 {
		return nil
	}
	rows := make([][]int, 0, 4)
	for i := 0; i < len(metrics); {
		for i < len(metrics) && strings.TrimSpace(metrics[i].Ch) == "" {
			i++
		}
		if i >= len(metrics) {
			break
		}
		start := i
		end := start
		width := float32(0)
		lastSpace := -1
		for end < len(metrics) {
			adv := miroAdvance(metrics[end], size)
			if end > start && width+adv > maxW {
				break
			}
			width += adv
			if metrics[end].Ch == " " {
				lastSpace = end
			}
			end++
		}
		if end < len(metrics) && lastSpace > start {
			end = lastSpace + 1
		}
		if end <= start {
			end = start + 1
		}
		rows = append(rows, []int{start, end})
		i = end
	}
	return rows
}

// miroRuneJitter 返回确定性的错落/旋转，使同一句每次绘制完全一致。
func miroRuneJitter(seed uint64, index int) (dy, angle float32) {
	x := uint32(seed) ^ uint32(index+1)*0x9e3779b1
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	y := x*0x846ca68b + 0x9e3779b9
	y ^= y >> 16
	dy = (float32(x%2001)/1000 - 1) * 0.055
	angle = (float32(y%2001)/1000 - 1) * 2.3
	return
}

// miroFitLine 在 maxW×maxH 里排一句歌词：从大字号往下试，直到所有行都
// 放得下。字太少时保持可读上限，字太多时最多缩到 miroMinFont。
func miroFitLine(metrics []miroGlyphMetric, maxW, maxH float32, seed uint64) miroLineLayout {
	if len(metrics) == 0 || maxW <= 0 || maxH <= 0 {
		return miroLineLayout{}
	}
	maxSize := min(miroMaxFont, min(maxW*0.16, maxH*0.55))
	if maxSize < miroMinFont {
		maxSize = miroMinFont
	}
	chosen := int(maxSize)
	var wraps [][]int
	for size := int(maxSize); size >= miroMinFont; size-- {
		wraps = miroWrapMetrics(metrics, maxW, float32(size))
		if float32(len(wraps))*float32(size)*miroLineHeight <= maxH || size == miroMinFont {
			chosen = size
			break
		}
	}
	size := float32(chosen)
	layout := miroLineLayout{Size: size, Rows: make([]miroRow, 0, len(wraps))}
	for _, span := range wraps {
		row := miroRow{}
		x := float32(0)
		for i := span[0]; i < span[1]; i++ {
			m := metrics[i]
			w := miroAdvance(m, size)
			dy, angle := miroRuneJitter(seed, i)
			row.Glyphs = append(row.Glyphs, miroPlacedGlyph{
				Ch: m.Ch, Index: i, X: x, W: w, Jitter: dy * size, Angle: angle,
			})
			x += w
		}
		row.Width = x
		layout.Width = max(layout.Width, row.Width)
		layout.Rows = append(layout.Rows, row)
	}
	layout.Height = float32(len(layout.Rows)) * size * miroLineHeight
	return layout
}

// miroGlyphTime 是一个字符的起笔时刻与书写时长，都相对整句起点。
type miroGlyphTime struct {
	Start time.Duration
	Dur   time.Duration
}

// miroGlyphTimes 给一句歌词的每个字符分配起笔时间。有逐字词片段时按词
// 起点铺开；只有整行时间时按字数错峰，前面的字仍留一点收笔时间，形成
// 连绵的手写感。
func miroGlyphTimes(line LyricLine, nextAt time.Duration) []miroGlyphTime {
	clusters := miroGraphemes(line.Text)
	n := len(clusters)
	if n == 0 {
		return nil
	}
	span := miroWriteSpan(line, nextAt)
	out := make([]miroGlyphTime, n)
	set := make([]bool, n)
	if len(line.Words) > 0 {
		cursor := 0
		for _, word := range line.Words {
			wr := miroGraphemes(word.Text)
			at := indexGraphemes(clusters, cursor, wr)
			if at < 0 {
				continue
			}
			start := max(time.Duration(0), word.At-line.At)
			per := word.Duration / time.Duration(max(1, len(wr)))
			if per < 70*time.Millisecond {
				per = 70 * time.Millisecond
			}
			for j := range wr {
				out[at+j] = miroGlyphTime{Start: start, Dur: per}
				set[at+j] = true
			}
			cursor = at + len(wr)
		}
	}
	// 没被词片段覆盖的字符（空格、词间隙）按所在位置补一个连续时间。
	overlap := 1.7
	step := float32(span) * 0.68 / float32(float64(n)-1+overlap)
	start0 := span * 6 / 100
	for i := range out {
		if set[i] {
			continue
		}
		start := start0 + time.Duration(float32(i)*step)
		dur := time.Duration(step * 2.2)
		if dur < 80*time.Millisecond {
			dur = 80 * time.Millisecond
		}
		out[i] = miroGlyphTime{Start: start, Dur: dur}
	}
	for i := range out {
		maxStart := span * 88 / 100
		if out[i].Start > maxStart {
			out[i].Start = maxStart
		}
		if out[i].Dur <= 0 {
			out[i].Dur = 80 * time.Millisecond
		}
	}
	return out
}

// miroWriteSpan 返回书写一句歌词的时长：句间隔很长（末句到曲终、长间奏）
// 时不要把所有字摊到整段，保持在几秒内写完，后续时间留给纸面停留。
func miroWriteSpan(line LyricLine, nextAt time.Duration) time.Duration {
	span := nextAt - line.At
	if n := len(line.Words); n > 0 {
		if end := line.Words[n-1].At + line.Words[n-1].Duration; end > line.At {
			if s := end - line.At + 300*time.Millisecond; s < span || span <= 0 {
				span = s
			}
		}
	}
	if span > 7*time.Second {
		span = 7 * time.Second
	}
	if span < 400*time.Millisecond {
		span = 400 * time.Millisecond
	}
	return span
}

// indexGraphemes 在 clusters[from:] 里找 sub，返回起始下标；找不到返回 -1。
func indexGraphemes(clusters []string, from int, sub []string) int {
	if len(sub) == 0 {
		return from
	}
	if from < 0 || from > len(clusters)-len(sub) {
		return -1
	}
	for i := from; i+len(sub) <= len(clusters); i++ {
		ok := true
		for j := range sub {
			if clusters[i+j] != sub[j] {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

// miroPageWindow 是一句歌词在纸面上停留的时间窗。
type miroPageWindow struct {
	Start, End  time.Duration
	Enter, Exit time.Duration
	Duration    time.Duration
}

// miroPageFor 按本句起点与下一句起点算停留窗；末句用歌曲时长兜底。
func miroPageFor(at, next time.Duration) miroPageWindow {
	if next <= at {
		next = at + 4*time.Second
	}
	span := next - at
	p := miroPageWindow{Start: at, End: next, Duration: span}
	p.Enter = min(160*time.Millisecond, span*3/10)
	p.Exit = min(160*time.Millisecond, span*22/100)
	if p.Enter <= 0 {
		p.Enter = time.Millisecond
	}
	if p.Exit <= 0 {
		p.Exit = time.Millisecond
	}
	return p
}

// miroPageMotion 返回整句的淡入淡出、上浮与缩放。still 为真时只保留
// 透明度（减少动态效果），不做位移缩放。
func miroPageMotion(p miroPageWindow, pos time.Duration, still bool) (opacity, lift, zoom float32) {
	elapsed := pos - p.Start
	if elapsed < 0 || pos >= p.End {
		return 0, 0, 1
	}
	opacity = miroEase(float32(elapsed)/float32(p.Enter)) * miroEase(float32(p.End-pos)/float32(p.Exit))
	lift = 24 * float32(math.Pow(float64(1-min(elapsed, 333*time.Millisecond).Seconds()/0.333), 3))
	zoom = 0.94 + 0.1*min(1, float32(elapsed)/float32(max(time.Millisecond, p.Duration)))
	if still {
		lift, zoom = 0, 1
	}
	return opacity, lift, zoom
}

func miroEase(t float32) float32 {
	t = clamp01(t)
	return 0.5 - 0.5*float32(math.Cos(math.Pi*float64(t)))
}

// miroContextDepth 按窗口大小决定上下各留几句弱化的歌词。
func miroContextDepth(w, h float32) (prev, next int) {
	switch {
	case w < 480 || h < 300:
		return 0, 0
	case w < 800 || h < 600:
		return 1, 1
	default:
		return 2, 2
	}
}

// miroContextLines 取当前句前后可显示的歌词，跳过空行；prev 按时间正序。
func miroContextLines(lines []LyricLine, cur, depth int) (prev, next []LyricLine) {
	if cur < 0 || cur >= len(lines) || depth <= 0 {
		return nil, nil
	}
	for i := cur - 1; i >= 0 && len(prev) < depth; i-- {
		if strings.TrimSpace(lines[i].Text) != "" {
			prev = append(prev, lines[i])
		}
	}
	for i, j := 0, len(prev)-1; i < j; i, j = i+1, j-1 {
		prev[i], prev[j] = prev[j], prev[i]
	}
	for i := cur + 1; i < len(lines) && len(next) < depth; i++ {
		if strings.TrimSpace(lines[i].Text) != "" {
			next = append(next, lines[i])
		}
	}
	return prev, next
}
