package ui

// 歌手页「热词词云」：把 artist_song_hotword 返回的频次词按字号分级，
// 用确定性的阿基米德螺旋做二维摆放；放不下的词跳过，绝不重叠。
//
// 对照上游 Artists/ArtistWordCloud.qml 的视觉意图（词越大越热），但布局
// 是纯客户端实现，不依赖上游的 QML 组件。

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// wordCloudItem 是布局输入；Weight 用于字号分级，Index 保留原顺序。
type wordCloudItem struct {
	Text   string
	Weight uint64
	Index  int
}

// wordCloudPlacement 是一个已摆放的词，坐标相对词云容器左上角。
type wordCloudPlacement struct {
	Text     string
	Index    int
	X, Y     float32
	W, H     float32
	FontSize float32
}

// wordCloudMinFont / wordCloudMaxFont 是词云字号范围（DIP）。
const (
	wordCloudMinFont = 15
	wordCloudMaxFont = 34
	wordCloudPad     = 5
)

// layoutWordCloud 做确定性螺旋摆放：最大权重在中心，其余按权重降序向外。
// 返回的词保证在 width×height 内且互不重叠（矩形含 padding）。
func layoutWordCloud(items []wordCloudItem, width, height float32) []wordCloudPlacement {
	if len(items) == 0 || width <= 0 || height <= 0 {
		return nil
	}
	words := append([]wordCloudItem(nil), items...)
	sort.SliceStable(words, func(i, j int) bool {
		if words[i].Weight != words[j].Weight {
			return words[i].Weight > words[j].Weight
		}
		return words[i].Index < words[j].Index
	})
	var minW, maxW uint64
	for i, w := range words {
		if i == 0 || w.Weight < minW {
			minW = w.Weight
		}
		if i == 0 || w.Weight > maxW {
			maxW = w.Weight
		}
	}
	fontSize := func(weight uint64) float32 {
		if maxW == minW {
			return (wordCloudMinFont + wordCloudMaxFont) / 2
		}
		t := float64(weight-minW) / float64(maxW-minW)
		return wordCloudMinFont + float32(t)*(wordCloudMaxFont-wordCloudMinFont)
	}
	out := make([]wordCloudPlacement, 0, len(words))
	cx, cy := width/2, height/2
	for _, word := range words {
		size := fontSize(word.Weight)
		w := estimateWordWidth(word.Text, size)
		h := size * 1.32
		if w > width || h > height {
			continue
		}
		placed := false
		for attempt := 0; attempt < 5000; attempt++ {
			angle := float64(attempt) * 0.55
			radius := 2.4 * math.Sqrt(float64(attempt))
			x := cx + float32(math.Cos(angle))*float32(radius) - w/2
			y := cy + float32(math.Sin(angle))*float32(radius) - h/2
			if x < 0 || y < 0 || x+w > width || y+h > height {
				continue
			}
			box := wordCloudPlacement{Text: word.Text, Index: word.Index, X: x, Y: y, W: w, H: h, FontSize: size}
			overlap := false
			for _, p := range out {
				if box.X < p.X+p.W+wordCloudPad*2 && box.X+box.W+wordCloudPad*2 > p.X &&
					box.Y < p.Y+p.H+wordCloudPad*2 && box.Y+box.H+wordCloudPad*2 > p.Y {
					overlap = true
					break
				}
			}
			if overlap {
				continue
			}
			out = append(out, box)
			placed = true
			break
		}
		if !placed {
			continue
		}
	}
	// 返回按原顺序，方便调用方稳定渲染。
	sort.SliceStable(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

// wordCloudLayoutKey 生成布局缓存键：容器尺寸 + 每个词条的顺序/权重/文本。
// 任意一项变化都重新布局，否则复用上一次结果。
func wordCloudLayoutKey(items []wordCloudItem, width, height float32) string {
	var b strings.Builder
	b.WriteString(strconv.FormatFloat(float64(width), 'f', 0, 32))
	b.WriteByte('x')
	b.WriteString(strconv.FormatFloat(float64(height), 'f', 0, 32))
	for _, item := range items {
		b.WriteByte('|')
		b.WriteString(strconv.Itoa(item.Index))
		b.WriteByte(':')
		b.WriteString(strconv.FormatUint(item.Weight, 10))
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(len(item.Text)))
		b.WriteByte(':')
		b.WriteString(item.Text)
	}
	return b.String()
}

// cachedWordCloudLayout 按输入缓存布局结果；词云每帧重算螺旋摆放很贵，
// 输入不变时直接复用。
func (s *Shell) cachedWordCloudLayout(items []wordCloudItem, width, height float32) []wordCloudPlacement {
	key := wordCloudLayoutKey(items, width, height)
	if key != s.wordCloudCacheKey {
		s.wordCloudCacheKey = key
		s.wordCloudCache = layoutWordCloud(items, width, height)
	}
	return s.wordCloudCache
}

// estimateWordWidth 估算单行文本宽度：CJK 按 1 em，ASCII 按 0.56 em。
func estimateWordWidth(text string, size float32) float32 {
	var units float32
	for _, r := range text {
		if r < 128 {
			units += 0.56
		} else {
			units += 1
		}
	}
	return units*size + 8
}

// artistWordCloud 画热词词云；点击词条触发按词找歌。
func (s *Shell) artistWordCloud(c *ui.Context, t *ui.Theme, words []ArtistHotwordRow) {
	if len(words) == 0 {
		return
	}
	winW, _ := c.Size()
	contentW := winW - s.sidebarWidthNow() - 2*PageInset - 24
	if contentW < 320 || winW == 0 {
		contentW = 640
	}
	const height = 200
	items := make([]wordCloudItem, 0, len(words))
	for i, w := range words {
		weight := uint64(1)
		if w.Frequency != nil {
			weight = *w.Frequency
		}
		items = append(items, wordCloudItem{Text: w.Word, Weight: weight, Index: i})
	}
	placed := s.cachedWordCloudLayout(items, contentW, height)
	box := ui.Box(c).FillWidth().Height(height)
	if len(placed) == 0 {
		// 窗口极窄时退化为可点击的文字流，保证功能不丢。
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for _, w := range words {
				word := w.Word
				if pillButton(c, nil, word, t.SurfaceHover, t.Text).Clicked() {
					s.ensureHotwordSongs(word)
				}
			}
		})
		return
	}
	box.Children(func() {
		for _, p := range placed {
			p := p
			word := p.Text
			active := s.artistHotwordActive == word
			bg := ui.Transparent
			if active {
				bg = t.Accent.Alpha(0.18)
			}
			color := t.Text
			weight := 500
			if active {
				color = t.Accent
				weight = 700
			}
			b := ui.ButtonBase(c).Absolute().Left(p.X).Top(p.Y).Height(p.H).
				Padding(1, 4).Radius(RadiusSmall).Background(bg).Label(word)
			b = b.Tooltip(word)
			b = b.Children(func() {
				ui.Text(c, word).FontSize(p.FontSize).FontWeight(weight).
					TextColor(color).SingleLine()
			})
			if b.Clicked() {
				s.ensureHotwordSongs(word)
			}
		}
	})
}
