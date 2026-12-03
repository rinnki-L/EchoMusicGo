package ui

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// ---- 云阶 ----

type stageUnit struct {
	from, to int
}

func stageUnits(words []LyricWord) []stageUnit {
	var units []stageUnit
	phrase := func(from, to int) {
		n := (to - from + 3) / 4
		if to-from <= 6 {
			n = 1
		}
		for k := 0; k < n; k++ {
			units = append(units, stageUnit{from + (to-from)*k/n, from + (to-from)*(k+1)/n})
		}
	}
	from := 0
	for i, w := range words {
		if i == from && len(units) > 0 && strings.TrimFunc(w.Text, isStageMark) == "" {
			units[len(units)-1].to = i + 1
			from = i + 1
			continue
		}
		last, _ := utf8.DecodeLastRuneInString(w.Text)
		if i+1 == len(words) || isStageMark(last) && !strings.ContainsRune("'’-", last) {
			phrase(from, i+1)
			from = i + 1
		}
	}
	return units
}

func isStageMark(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) }

func stageWordsLength(words []LyricWord) int {
	n := 0
	for _, w := range words {
		n += utf8.RuneCountInString(strings.TrimSpace(w.Text))
	}
	return n
}

type stagePartitaRow struct {
	from, to int
	x, y     float32
	scale    float32
	left     bool
}

func stagePartitaRows(line LyricLine, words []LyricWord, h float32) []stagePartitaRow {
	units := stageUnits(words)
	if len(units) == 0 {
		return nil
	}
	seed, k := float64(line.At/time.Millisecond)/1000, 0.0
	random := func() float32 { k++; return stageRandom(seed, k) }
	count := min(len(units), max(1, int(h*0.65/100)))
	rows := make([]stagePartitaRow, 0, count)
	left, unit := len(units), 0
	for i := 0; i < count; i++ {
		n := left
		if i < count-1 {
			avg := float32(left) / float32(count-i)
			n = min(int(math.Ceil(float64(avg*1.5))), max(1, int(math.Round(float64(avg+(random()-0.5)*avg)))))
		}
		n = max(1, min(n, left-(count-i-1)))
		stagger := 20 + random()*80
		r := stagePartitaRow{
			from:  units[unit].from,
			to:    units[unit+n-1].to,
			x:     stagger,
			y:     (float32(i) - float32(count-1)/2) * 2.5,
			scale: 0.8 + random()*0.9,
			left:  i%2 == 0,
		}
		if r.left {
			r.x = -stagger
		}
		rows = append(rows, r)
		unit += n
		left -= n
	}
	return rows
}

// npPartitaLine 是云阶：分行错落，每行从一侧滑入，词再弹入。
func (s *Shell) npPartitaLine(c *ui.Context, line LyricLine, words []LyricWord, pos time.Duration, f, h float32, accent ui.Color) {
	const lookahead = 80 * time.Millisecond
	rows := stagePartitaRows(line, words, h)
	if stageWordsLength(words) > 40 {
		f *= 0.8
	}
	f *= 0.8
	white := ui.Hex("#ffffff")
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
		for ri, row := range rows {
			ws := words[row.from:row.to]
			since := float32((pos - (ws[0].At - lookahead)).Seconds())
			end := float32((pos - (ws[len(ws)-1].At + max(ws[len(ws)-1].Duration, 150*time.Millisecond))).Seconds())
			side := float32(40)
			if row.left {
				side = -40
			}
			x, scale, opacity := row.x+side, float32(0.85), float32(0)
			if since > 0 {
				e := springStep(since)
				x, scale, opacity = stageLerp(row.x+side, row.x, e), stageLerp(0.85, 1, e), stageClamp01(since/0.1)
			}
			guide, color, alpha := stageEaseOut(since/0.4), white, float32(0.14)
			switch {
			case end > 0:
				alpha = 0.22
			case since > 0:
				color, alpha = accent, 1
			}
			shapes := make([]stageWordShape, len(ws))
			widths := make([]float32, len(ws))
			seed := float64(ws[0].At/time.Millisecond) / 1000
			for i, w := range ws {
				widths[i], _ = c.MeasureText(0, ui.Span{Text: w.Text, Size: f, Weight: 800})
				wsd := seed + float64(i)*7.13
				shapes[i] = stageWordShape{
					x:      (stageRandom(wsd, 1) - 0.5) * 12,
					y:      (stageRandom(wsd, 2) - 0.5) * 12,
					rotate: (stageRandom(wsd, 3) - 0.5) * 6,
					scale:  row.scale,
					drift:  (stageRandom(wsd, 8) - 0.5) * 20,
				}
			}
			spaceStageWords(shapes, widths, f*0.1)
			shapes[len(shapes)-1].margin = 0
			shapes[len(shapes)-1].last = ri == len(rows)-1
			pad := f * (row.scale*1.4 - 1) / 2
			rowEl := ui.Row(c).AlignItems(ui.Center).Padding(3, 8).
				Margin(max(0, pad), 0, max(0, pad)+10, 0).
				Translate(x, row.y).Scale(scale, scale).Opacity(opacity)
			rowEl.Draw(func(p *ui.Painter, r ui.Rect) {
				if guide <= 0 {
					return
				}
				cc := color.Alpha(alpha * guide)
				bottom := r.Y + r.H
				if row.left {
					p.Line(r.X-8, bottom+16, r.X-8, bottom+16-32*guide, 1, cc)
					p.Line(r.X-16, bottom+8, r.X-16+(r.W+36)*guide, bottom+8, 1, cc)
				} else {
					p.Line(r.X+r.W+8, bottom+16, r.X+r.W+8, bottom+16-32*guide, 1, cc)
					p.Line(r.X+r.W+16, bottom+8, r.X+r.W+16-(r.W+36)*guide, bottom+8, 1, cc)
				}
			})
			rowEl.Children(func() {
				for i, w := range ws {
					s.npStageWord(c, w, shapes[i], pos, f, accent)
				}
			})
		}
	})
}
