package ui

// 「群唱」播放页皮肤的纯布局层：把定时歌词编排成确定性的聊天气泡消息流。
//
// 与上游 Folia cappella（AGPL-3.0，只读参考）的对应关系：
//   - 每句歌词是一条消息，左右分侧由固定序列 + 基于歌曲时间轴的稳定抖动决定；
//   - 短句有概率沿用上一位说话者（跟进消息），每隔若干句强制换到右侧；
//   - 当前句字号/内边距最大，历史句缩小并降低不透明度；
//   - 头像不引入外部资源：右侧用当前封面缩略图，左侧按序号取圆形渐变色块。
//
// 这里不做任何 ui.Context 调用，尺寸用字符宽度估算，因此可表驱动测试；
// 渲染层只消费这里的计划，不重复计算换行/高度。

import (
	"strings"
	"time"
	"unicode"
)

const (
	cappellaActiveFontSize   float32 = 23
	cappellaInactiveFontSize float32 = 17
	cappellaLineHeight       float32 = 1.45
	cappellaSecondaryHeight  float32 = 1.35

	cappellaActivePadX   float32 = 20
	cappellaActivePadY   float32 = 15
	cappellaInactivePadX float32 = 14
	cappellaInactivePadY float32 = 10

	cappellaAvatarGap = float32(10)
	cappellaRowGap    = float32(10)

	cappellaMaxBubbleWidth     float32 = 620
	cappellaMaxChatWidth       float32 = 920
	cappellaNarrowWidth        float32 = 640
	cappellaSidePadMin         float32 = 16
	cappellaSidePadMax         float32 = 48
	cappellaMinBubbleWidth     float32 = 64
	cappellaMaxPrimaryLines            = 5
	cappellaMaxSecondaryLines          = 2
	cappellaMaxVisibleMessages         = 16
)

// 气泡左右侧。
const (
	cappellaSideLeft = iota
	cappellaSideRight
)

// cappellaMetrics 是一个气泡在给定字体/内边距下的尺寸估算。
type cappellaMetrics struct {
	Width             float32
	Height            float32
	PrimaryLines      int
	TranslationLines  int
	RomanizationLines int
}

// cappellaPlan 是一句歌词的静态排布（与播放进度无关）。
type cappellaPlan struct {
	Index        int
	Side         int
	Avatar       int
	Text         string
	Translation  string
	Romanization string
	At           time.Duration
	End          time.Duration
	Words        []LyricWord
	Active       cappellaMetrics
	Inactive     cappellaMetrics
}

// cappellaLayout 是一份歌词文档在某个宽度下的完整排布。
type cappellaLayout struct {
	ChatWidth float32
	SidePad   float32
	Avatar    float32
	BubbleMax float32
	Plans     []cappellaPlan
}

// cappellaVisible 是当前视口里要画的一条消息。
type cappellaVisible struct {
	Plan   *cappellaPlan
	Active bool
}

// clampCappella 收敛到 [lo, hi]。
func clampCappella(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// cappellaSidePad 按窗口宽度给消息流左右留白。
func cappellaSidePad(width float32) float32 {
	return clampCappella(width*0.04, cappellaSidePadMin, cappellaSidePadMax)
}

// cappellaAvatarSize 在窄窗缩小头像，给气泡让出宽度。
func cappellaAvatarSize(width float32) float32 {
	switch {
	case width >= 520:
		return 38
	case width >= 380:
		return 32
	default:
		return 26
	}
}

// cappellaBubbleLimit 计算气泡最大宽度与头像尺寸，保证一行消息不溢出。
func cappellaBubbleLimit(width float32) (bubbleMax, avatar float32) {
	if width <= 0 {
		width = 640
	}
	sidePad := cappellaSidePad(width)
	avatar = cappellaAvatarSize(width)
	panel := width - 2*sidePad
	if panel < 80 {
		panel = 80
	}
	ratio := float32(0.68)
	if width < cappellaNarrowWidth {
		ratio = 0.82
	}
	fit := panel - avatar - cappellaAvatarGap
	bubbleMax = panel*ratio - avatar - cappellaAvatarGap
	if bubbleMax > cappellaMaxBubbleWidth {
		bubbleMax = cappellaMaxBubbleWidth
	}
	if bubbleMax > fit {
		bubbleMax = fit
	}
	if bubbleMax < 48 {
		bubbleMax = max(float32(24), min(float32(48), fit))
	}
	return bubbleMax, avatar
}

// cappellaTextWidth 估算单行文本宽度：ASCII 0.56em、空格 0.32em、其余 1em。
// 与词云使用的估算同源，但去掉固定 padding，便于气泡精确累加内边距。
func cappellaTextWidth(text string, size float32) float32 {
	var units float32
	for _, r := range text {
		switch {
		case r == ' ' || r == '\t':
			units += 0.32
		case r < 128:
			units += 0.56
		default:
			units += 1
		}
	}
	return units * size
}

// cappellaWrapLines 估算文本在 maxWidth 内的换行数。显式换行直接断行，
// 其余按字符宽度贪心折行（与渲染层 overflow-wrap:anywhere 的语义一致）。
func cappellaWrapLines(text string, maxWidth, size float32) int {
	if text == "" || maxWidth <= 0 || size <= 0 {
		return 0
	}
	lines := 1
	x := float32(0)
	for _, r := range text {
		if r == '\n' {
			lines++
			x = 0
			continue
		}
		w := cappellaTextWidth(string(r), size)
		if x > 0 && x+w > maxWidth {
			lines++
			x = 0
		}
		if w > maxWidth {
			w = maxWidth
		}
		x += w
	}
	return lines
}

// cappellaMeasureBubble 估算一个气泡的宽高与各行数。
func cappellaMeasureBubble(text, translation, romanization string, maxTextWidth, fontSize, padX, padY float32) cappellaMetrics {
	if maxTextWidth < 24 {
		maxTextWidth = 24
	}
	primary := cappellaWrapLines(text, maxTextWidth, fontSize)
	if primary > cappellaMaxPrimaryLines {
		primary = cappellaMaxPrimaryLines
	}
	if text != "" && primary == 0 {
		primary = 1
	}
	secondarySize := max(float32(12), fontSize*0.62)
	translationLines := 0
	if translation != "" {
		translationLines = min(cappellaWrapLines(translation, maxTextWidth, secondarySize), cappellaMaxSecondaryLines)
	}
	romanizationLines := 0
	if romanization != "" {
		romanizationLines = min(cappellaWrapLines(romanization, maxTextWidth, secondarySize), cappellaMaxSecondaryLines)
	}

	height := padY*2 + float32(primary)*fontSize*cappellaLineHeight
	if translationLines > 0 {
		height += 4 + float32(translationLines)*secondarySize*cappellaSecondaryHeight
	}
	if romanizationLines > 0 {
		height += 4 + float32(romanizationLines)*secondarySize*cappellaSecondaryHeight
	}
	// 1px 描边占 border-box 的宽高，计入两侧与上下。
	height += 2

	width := maxTextWidth + padX*2 + 2
	// 单行短句按内容收窄；多行或副行换行时用满可用宽度。
	if primary <= 1 && translationLines <= 1 && romanizationLines <= 1 {
		longest := cappellaTextWidth(text, fontSize)
		if translation != "" {
			longest = max(longest, cappellaTextWidth(translation, secondarySize))
		}
		if romanization != "" {
			longest = max(longest, cappellaTextWidth(romanization, secondarySize))
		}
		width = clampCappella(longest+padX*2+2, cappellaMinBubbleWidth, maxTextWidth+padX*2+2)
	}
	if height < padY*2+fontSize*cappellaLineHeight+2 {
		height = padY*2 + fontSize*cappellaLineHeight + 2
	}
	return cappellaMetrics{
		Width:             width,
		Height:            height,
		PrimaryLines:      primary,
		TranslationLines:  translationLines,
		RomanizationLines: romanizationLines,
	}
}

// cappellaCompactLen 返回去掉空白后的字符数，用来判断短句。
func cappellaCompactLen(text string) int {
	n := 0
	for _, r := range text {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

// cappellaSeed 是按盐、行起始时间与行号散列的稳定 0..1 值。
// 同一首歌每次打开都得到同一套分侧，不随帧变化。
func cappellaSeed(salt string, at time.Duration, index int) float32 {
	h := uint32(2166136261)
	for _, r := range salt {
		h ^= uint32(r)
		h *= 16777619
	}
	n := uint64(at / time.Millisecond)
	for i := 0; i < 8; i++ {
		h ^= uint32(n & 0xff)
		h *= 16777619
		n >>= 8
	}
	h ^= uint32(index + 1)
	h *= 16777619
	return float32(h>>8) / float32(uint32(1)<<24)
}

// cappellaLineEnd 用下一行起点作为本行结束；最后一行给一个 5 秒的展示窗。
func cappellaLineEnd(lines []LyricLine, i int) time.Duration {
	at := lines[i].At
	if i+1 < len(lines) && lines[i+1].At > at {
		return lines[i+1].At
	}
	return at + 5*time.Second
}

// buildCappellaLayout 生成整份歌词的消息计划。只依赖歌词与宽度，
// 由调用方按 (lyricDoc, width) 缓存。
func buildCappellaLayout(lines []LyricLine, width float32) cappellaLayout {
	if width <= 0 {
		width = 640
	}
	// 宽窗把聊天列限制在 920 内居中，左右气泡不再贴屏幕两侧。
	chatWidth := min(width, cappellaMaxChatWidth)
	bubbleMax, avatar := cappellaBubbleLimit(chatWidth)
	layout := cappellaLayout{
		ChatWidth: chatWidth,
		SidePad:   cappellaSidePad(chatWidth),
		Avatar:    avatar,
		BubbleMax: bubbleMax,
		Plans:     make([]cappellaPlan, 0, len(lines)),
	}
	if len(lines) == 0 {
		return layout
	}

	// 与 Folia 的 sideSequence 同构：左、右、左、右、右，随后按稳定抖动翻转。
	sequence := [...]int{cappellaSideLeft, cappellaSideRight, cappellaSideLeft, cappellaSideRight, cappellaSideRight}
	seqCursor := 0
	nextLeftAvatar := 0
	lastSide := cappellaSideLeft
	lastAvatar := 0

	for i := range lines {
		line := lines[i]
		text := strings.TrimRight(line.Text, "\r")
		compact := cappellaCompactLen(text)
		forceRight := (i+1)%5 == 0
		carry := false
		if !forceRight && i > 0 && compact <= 12 && cappellaSeed("carry", line.At, i) <= 0.68 {
			carry = true
		}
		side := sequence[seqCursor%len(sequence)]
		if !forceRight && !carry && cappellaSeed("flip", line.At, i) < 0.18 {
			if side == cappellaSideLeft {
				side = cappellaSideRight
			} else {
				side = cappellaSideLeft
			}
		}
		if forceRight {
			side = cappellaSideRight
		}
		if carry {
			side = lastSide
		}

		avatarIndex := 8
		if side == cappellaSideLeft {
			if carry {
				avatarIndex = lastAvatar
			} else {
				avatarIndex = nextLeftAvatar % 5
				nextLeftAvatar++
			}
		}

		active := cappellaMeasureBubble(text, line.Translation, line.Romanization,
			max(float32(24), bubbleMax-2*cappellaActivePadX-2), cappellaActiveFontSize,
			cappellaActivePadX, cappellaActivePadY)
		inactive := cappellaMeasureBubble(text, line.Translation, line.Romanization,
			max(float32(24), bubbleMax-2*cappellaInactivePadX-2), cappellaInactiveFontSize,
			cappellaInactivePadX, cappellaInactivePadY)

		layout.Plans = append(layout.Plans, cappellaPlan{
			Index:        i,
			Side:         side,
			Avatar:       avatarIndex,
			Text:         text,
			Translation:  line.Translation,
			Romanization: line.Romanization,
			At:           line.At,
			End:          cappellaLineEnd(lines, i),
			Words:        line.Words,
			Active:       active,
			Inactive:     inactive,
		})

		if forceRight {
			seqCursor = 0
		} else if !carry {
			seqCursor++
		}
		lastSide = side
		if side == cappellaSideLeft {
			lastAvatar = avatarIndex
		}
	}
	return layout
}

// appendCappellaVisible 从当前行向前挑选能放进 feedHeight 的消息，
// 复用 dst 的底层数组，避免每帧分配大切片。返回顺序为旧→新。
func appendCappellaVisible(dst []cappellaVisible, layout *cappellaLayout, current int, feedHeight float32) []cappellaVisible {
	dst = dst[:0]
	if layout == nil || len(layout.Plans) == 0 || feedHeight <= 0 {
		return dst
	}
	if current < 0 {
		current = 0
	}
	if current >= len(layout.Plans) {
		current = len(layout.Plans) - 1
	}
	used := float32(0)
	count := 0
	for i := current; i >= 0; i-- {
		plan := &layout.Plans[i]
		if plan.Text == "" && plan.Translation == "" && plan.Romanization == "" {
			continue
		}
		height := plan.Inactive.Height
		if i == current {
			height = plan.Active.Height
		}
		if used+height+cappellaRowGap > feedHeight && count >= 2 {
			break
		}
		used += height + cappellaRowGap
		dst = append(dst, cappellaVisible{Plan: plan, Active: i == current})
		count++
		if count >= cappellaMaxVisibleMessages {
			break
		}
	}
	for i, j := 0, len(dst)-1; i < j; i, j = i+1, j-1 {
		dst[i], dst[j] = dst[j], dst[i]
	}
	return dst
}

// cappellaRevealedRunes 返回 position 时当前句应显示的字数。有逐字片段时
// 按片段时长内插；纯 LRC 按本句时间窗线性展开，保证「逐字显示」语义。
func cappellaRevealedRunes(text string, words []LyricWord, at, end, position time.Duration) int {
	runes := []rune(text)
	n := len(runes)
	if n == 0 || position <= at {
		return 0
	}
	if end > at && position >= end {
		return n
	}
	if len(words) > 0 {
		done := 0
		for _, word := range words {
			wc := len([]rune(word.Text))
			if wc == 0 {
				continue
			}
			if position < word.At {
				break
			}
			if word.Duration > 0 && position < word.At+word.Duration {
				frac := float32(position-word.At) / float32(word.Duration)
				done += int(frac * float32(wc))
				return min(done, n)
			}
			done += wc
		}
		return min(done, n)
	}
	if end <= at {
		return n
	}
	frac := float32(position-at) / float32(end-at)
	if frac <= 0 {
		return 0
	}
	if frac >= 1 {
		return n
	}
	return min(n, int(frac*float32(n)))
}
