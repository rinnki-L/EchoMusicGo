package ui

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// ---- 倾诉 ----

const tiltLead = 250 * time.Millisecond

type tiltPart struct {
	from, to   int
	lean, tail bool
}

func tiltParts(line LyricLine, words []LyricWord, fits func([]tiltPart) bool) []tiltPart {
	units := stageUnits(words)
	if len(units) == 0 {
		return nil
	}
	seed := float64(line.At/time.Millisecond) / 1000
	chars := stageWordsLength(words)
	score := math.Log(float64(chars)+4) / math.Log(24) * float64(stageRandom(seed, 1)*0.6+0.7) * 0.75
	n := 4
	for i, at := range []float64{0.45, 1.05, 1.7} {
		if score < at {
			n = i + 1
			break
		}
	}
	var parts []tiltPart
	for {
		parts = splitStageParts(words, units, min(n, len(units)))
		var lean []int
		for i := range parts {
			if stageRandom(seed, 100+float64(i)) < 0.35 {
				lean = append(lean, i)
			}
		}
		if len(lean) > 0 {
			parts[lean[int(stageRandom(seed, 200)*float32(len(lean)))]].lean = true
		}
		if n >= 4 || n >= len(units) || fits(parts) {
			break
		}
		n++
	}
	if k := len(parts); k > 1 && !parts[k-1].lean {
		last, before := stageWordsLength(words[parts[k-1].from:parts[k-1].to]), stageWordsLength(words[parts[k-2].from:parts[k-2].to])
		parts[k-1].tail = last <= 2 && last*2 <= before
	}
	return parts
}

func splitStageParts(words []LyricWord, units []stageUnit, n int) []tiltPart {
	total := float32(stageWordsLength(words))
	before := make([]float32, len(units)+1)
	for i, u := range units {
		before[i+1] = before[i] + float32(stageWordsLength(words[u.from:u.to]))
	}
	parts := make([]tiltPart, 0, n)
	from := 0
	for k := 1; k < n; k++ {
		at, best := -1, float32(0)
		for cut := from + 1; cut <= len(units)-(n-k); cut++ {
			d := float32(math.Abs(float64(before[cut] - total*float32(k)/float32(n))))
			if last, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(words[units[cut-1].to-1].Text)); unicode.IsPunct(last) {
				d -= total * 0.15
			}
			if at < 0 || d < best {
				at, best = cut, d
			}
		}
		parts = append(parts, tiltPart{from: units[from].from, to: units[at-1].to})
		from = at
	}
	return append(parts, tiltPart{from: units[from].from, to: units[len(units)-1].to})
}

// npTiltLine 是倾诉：断成几段，一段倾斜；字随唱到涨缩。
func npTiltLine(c *ui.Context, line LyricLine, words []LyricWord, pos time.Duration, w float32, accent ui.Color, sparks bool) {
	size := min(w*0.06875, 90)
	avail := w * 0.85
	style := func(p tiltPart) (weight int, spacing float32) {
		if p.lean {
			return 300, 0.15
		}
		return 400, 0.08
	}
	width := func(p tiltPart) float32 {
		weight, spacing := style(p)
		text := ""
		for _, w := range words[p.from:p.to] {
			text += w.Text
		}
		text = strings.TrimSpace(text)
		tw, _ := c.MeasureText(0, ui.Span{Text: text, Size: size, Weight: weight})
		return tw + float32(utf8.RuneCountInString(text))*size*spacing
	}
	widest := func(parts []tiltPart) float32 {
		m := float32(0)
		for _, p := range parts {
			m = max(m, width(p))
		}
		return m
	}
	parts := tiltParts(line, words, func(parts []tiltPart) bool { return widest(parts) <= avail })
	if m := widest(parts); m > avail {
		size *= max(0.5, avail/m)
	}
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(14).PassThrough().Children(func() {
		for pi, part := range parts {
			npTiltPartView(c, words[part.from:part.to], part, pos, size, accent, sparks, pi == len(parts)-1)
		}
	})
}

func npTiltPartView(c *ui.Context, words []LyricWord, part tiltPart, pos time.Duration, size float32, accent ui.Color, sparks, last bool) {
	white := ui.Hex("#ffffff")
	ease := func(t float32) float32 { t = stageClamp01(t); return 1 - (1-t)*(1-t) }
	since := float32((pos - (words[0].At - tiltLead)).Seconds())
	weight, spacing, gap, color, pulse := 400, float32(0.08), float32(0.25), white, float32(0.15)
	in := ease(since / 0.55)
	rise, scale, stagger := 20*(1-in), float32(1), float32(0.04)
	if part.lean {
		weight, spacing, gap, color, pulse = 300, 0.15, 0.35, accent, 0.18
		in = ease(since / 0.6)
		rise, scale, stagger = 24*(1-in), 0.92+0.08*in, 0.05
	} else if part.tail {
		size *= 1.18
	}
	row := ui.Row(c).AlignItems(ui.Center).Translate(0, rise).Scale(scale, scale).Opacity(in)
	row.Children(func() {
		k := 0
		for wi, word := range words {
			text := strings.TrimRightFunc(word.Text, unicode.IsSpace)
			n := utf8.RuneCountInString(text)
			each := word.Duration / time.Duration(max(n, 1))
			i := 0
			for _, r := range text {
				if unicode.IsSpace(r) {
					ui.Box(c).Width(size * gap)
					i++
					continue
				}
				start := word.At + time.Duration(i)*each
				d := float32(min(max(each.Seconds(), 0.2), 0.9))
				t := float32((pos - start).Seconds())
				swell := float32(0)
				switch {
				case t < 0:
				case t <= d:
					swell = float32(math.Sin(float64(t / d * math.Pi)))
				default:
					swell = 0.25 * stageClamp01((t-d)/(d*1.2))
				}
				s := 1 + swell*pulse
				shown := ease((since - float32(k)*stagger) / 0.5)
				ch := ui.Text(c, string(r)).FontSize(size).FontWeight(weight).NoWrap().
					TextColor(color).MarginEnd(size*spacing).Opacity(shown).Scale(s, s)
				if part.lean {
					y := size / 6 * (2 - shown)
					if k%2 == 0 {
						y = -y
					}
					ch.Italic().LineHeight(1.25).Translate(0, y)
				} else {
					ch.LineHeight(1.35)
				}
				if sparks && i == 0 {
					npStageSparks(ch, t, float64(word.At/time.Millisecond), last && wi == len(words)-1, accent)
				}
				i++
				k++
			}
			if text != word.Text && wi < len(words)-1 {
				ui.Box(c).Width(size * gap)
			}
		}
	})
}

// npInterlude 是开唱前的三点呼吸。
func npInterlude(c *ui.Context, pos, from, to time.Duration, white ui.Color) {
	progress := stageClamp01(float32((pos - from).Seconds() / max(0.1, (to-from).Seconds())))
	breath := 1 + 0.12*float32(math.Sin(float64(c.Now().UnixMilli())/420))
	ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(18).PassThrough().Children(func() {
		for i := 0; i < 3; i++ {
			lit := stageClamp01(progress*3 - float32(i))
			ui.Box(c).Size(16, 16).Radius(8).Background(white.Alpha(0.2+0.7*lit)).Scale(breath, breath)
		}
	})
	if progress < 1 {
		c.After(100 * time.Millisecond)
	}
}
