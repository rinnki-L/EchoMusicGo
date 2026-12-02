package ui

// 律动页（Cloudy ui_stage.go / ui_stage_styles.go 的移植，AGPL-3.0）：
// 满屏巨幕歌词，三种逐词/逐字动画——流光（Folia 经典：词从四周弹入、发光、
// 落定后轻微漂移）、云阶（分行错落，每行从一侧滑入，词再弹入）、倾诉（断成
// 几段，字形随唱到而涨缩，其中一段倾斜）；火花跟随每个词落地向外迸射。
// 底部细条：左封面与歌曲信息、中播放控件、右时间，上方一条进度。

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// stageWordShape 是词在一次布局里的位置与姿态（同一行每次都一样）。
type stageWordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32
	last                       bool
}

func stageClamp01(v float32) float32    { return min(1, max(0, v)) }
func stageLerp(a, b, t float32) float32 { return a + (b-a)*t }
func stageEaseOut(t float32) float32 {
	t = stageClamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

// stageRandom 是由行与词决定的小随机数，保证同一行每次都一样。
func stageRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}

// springStep 是临界阻尼弹簧（Folia 的 200/20）t 秒后走到的比例：
// 略有过冲，约半秒落定。
func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

// stageShapes 按字号 f 给一行词算出姿态与间距。
func stageShapes(c *ui.Context, words []LyricWord, f float32) []stageWordShape {
	seed := float64(words[0].At / time.Millisecond)
	shapes := make([]stageWordShape, len(words))
	widths := make([]float32, len(words))
	for i, w := range words {
		widths[i], _ = c.MeasureText(0, ui.Span{Text: w.Text, Size: f, Weight: 800})
	}
	for i := range words {
		ws := seed + float64(i)
		shapes[i] = stageWordShape{
			x:      (stageRandom(ws, 1) - 0.5) * 36,
			y:      (stageRandom(ws, 2) - 0.5) * 36,
			rotate: (stageRandom(ws, 3) - 0.5) * 10,
			scale:  1.1 + stageRandom(ws, 4)*0.2,
			drift:  (stageRandom(ws, 5) - 0.5) * 10,
		}
	}
	spaceStageWords(shapes, widths, f*0.08)
	if len(shapes) > 0 {
		shapes[len(shapes)-1].last = true
	}
	return shapes
}

// spaceStageWords 给每个词留出它涨大与漂移的余地。
func spaceStageWords(shapes []stageWordShape, widths []float32, gap float32) {
	for i := range shapes {
		grow := widths[i] * (shapes[i].scale*1.4 - 1) / 2
		next, toward := float32(0), float32(0)
		if i+1 < len(shapes) {
			next = widths[i+1] * (shapes[i+1].scale*1.4 - 1) / 2
			toward = shapes[i].x - shapes[i+1].x
		}
		shapes[i].margin = max(2*gap, grow+next+toward+gap)
	}
}

// npStageWords 取当前行的逐词数据；纯 LRC 没有逐词片段时按字均分时间合成，
// 让律动页在纯文本歌词上也有动画。
func npStageWords(line LyricLine, nextAt time.Duration) []LyricWord {
	if len(line.Words) > 0 {
		return line.Words
	}
	runes := []rune(line.Text)
	if len(runes) == 0 {
		return nil
	}
	span := nextAt - line.At
	if span <= 0 || span > 8*time.Second {
		span = 4 * time.Second
	}
	n := len(runes)
	// 每 1–2 个字符一段。
	step := 1
	if n > 16 {
		step = 2
	}
	var out []LyricWord
	for i := 0; i < n; i += step {
		j := min(i+step, n)
		at := line.At + time.Duration(float64(span)*float64(i)/float64(n))
		dur := time.Duration(float64(span) * float64(j-i) / float64(n))
		out = append(out, LyricWord{At: at, Duration: dur, Text: string(runes[i:j])})
	}
	return out
}

// npStage 是律动页。
func (s *Shell) npStage(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	ui.Box(c).Absolute().Left(0).Top(0).FillWidth().Height(h-140).
		Padding(40, max(float32(24), w*0.1)).Children(func() {
		s.npStageShow(c, pos, accent, w, h-140)
	})
	// 底部细条。
	ui.Column(c).Absolute().Left(0).Bottom(0).FillWidth().Padding(0, 40, 28, 40).Gap(10).Children(func() {
		dur := s.playerDuration()
		hi := dur.Seconds()
		if hi <= 0 {
			hi = 1
		}
		if !s.seeking {
			s.seekValue = clampF(float64(pos.Seconds()), 0, hi)
		}
		ui.Box(c).FillWidth().Children(func() {
			bar := ui.Slider(c, &s.seekValue, 0, hi).FillWidth()
			if bar.Dragging() || bar.Changed() {
				s.seeking = true
			}
			if s.seeking && !bar.Dragging() {
				if s.player != nil && dur > 0 {
					s.player.Seek(time.Duration(s.seekValue * float64(time.Second)))
				}
				s.seeking = false
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Row(c).Grow(1).Basis(0).Gap(12).AlignItems(ui.Center).Children(func() {
				s.coverElem(c, s.nowPlaying.CoverURL, 44, 44, CoverMedia)
				ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, songTitle(s.nowPlaying)).FontSize(14).FontWeight(700).SingleLine().TextColor(white)
					ui.Text(c, joinArtists(s.nowPlaying.Artists)).FontSize(12).TextColor(white.Alpha(0.55)).SingleLine()
				})
			})
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				if iconButtonColor(c, iconPrev, "上一首", "上一首", white).Clicked() {
					s.prevSong()
				}
				if accentPlayButton(c, s.npPlaying(), 44).Clicked() {
					s.togglePlay()
				}
				if iconButtonColor(c, iconNext, "下一首", "下一首", white).Clicked() {
					s.nextSong()
				}
			})
			ui.Row(c).Grow(1).Basis(0).Justify(ui.End).Children(func() {
				ui.Text(c, formatClock(pos)+" / "+formatClock(dur)).FontSize(12).
					TextColor(white.Alpha(0.55))
			})
		})
	})
}

// npStageShow 按风格画当前行，并按需要请求下一帧（动画跟随播放位置）。
func (s *Shell) npStageShow(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32) {
	white := ui.Hex("#ffffff")
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "♪ 暂无歌词").FontSize(min(64, max(36, w*0.045)) * 0.5).
				FontWeight(700).TextColor(white.Alpha(0.4))
		})
		return
	}
	cur := s.lyricIndexAt(pos)
	playing := s.npPlaying()
	if cur < 0 {
		// 开唱前：三点呼吸，往下填充。
		npInterlude(c, pos, 0, s.lyricDoc.Lines[0].At, white)
		if playing {
			c.After(min(100*time.Millisecond, s.lyricDoc.Lines[0].At-pos))
		}
		return
	}
	line := s.lyricDoc.Lines[cur]
	nextAt := line.At + 5*time.Second
	if cur+1 < len(s.lyricDoc.Lines) {
		nextAt = s.lyricDoc.Lines[cur+1].At
	}
	words := npStageWords(line, nextAt)
	if len(words) == 0 {
		return
	}
	f := min(float32(64), max(float32(36), w*0.045))
	// 下一句到达前保持刷新，词随唱到弹入/发光。
	if playing {
		c.After(33 * time.Millisecond)
	}
	switch s.npStageStyle {
	case 1:
		s.npPartitaLine(c, line, words, pos, f, h, accent)
	case 2:
		npTiltLine(c, line, words, pos, w, accent, s.npSparks)
	default:
		s.npClassicLine(c, line, words, pos, f, w, h, accent)
	}
}

// npClassicLine 是流光：一行词，居中/偏侧，每词弹簧落位并发光。
func (s *Shell) npClassicLine(c *ui.Context, line LyricLine, words []LyricWord, pos time.Duration, f, w, h float32, accent ui.Color) {
	shapes := stageShapes(c, words, f)
	seed := float64(line.At / time.Millisecond)
	aligns := []ui.Align{ui.Start, ui.Center, ui.End}
	lifts := []float32{-0.14, 0, 0.12}
	justify := aligns[int(seed)%3]
	lift := lifts[int(seed*2)%3] * h
	ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(0, w*0.08).
		Wrap().Justify(justify).AlignContent(ui.Center).AlignItems(ui.Center).
		Translate(0, lift).PassThrough().Children(func() {
		for i, word := range words {
			s.npStageWord(c, word, shapes[i], pos, f, accent)
		}
	})
	// 底部：下一句。
	npStageNext(c, s, pos, words[len(words)-1].At+max(words[len(words)-1].Duration, 150*time.Millisecond))
}

// npStageNext 在底部显示下一句（淡）。
func npStageNext(c *ui.Context, s *Shell, pos time.Duration, lineEnd time.Duration) {
	cur := s.lyricIndexAt(pos)
	if s.lyricDoc == nil || cur < 0 || cur+1 >= len(s.lyricDoc.Lines) {
		return
	}
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(20).AlignItems(ui.Center).PassThrough().Children(func() {
		ui.Text(c, s.convertText(s.lyricDoc.Lines[cur+1].Text)).FontSize(14).
			TextColor(ui.Hex("#ffffff").Alpha(0.32)).TextAlign(ui.Center).SingleLine()
	})
	_ = lineEnd
}

// npStageWord 画一个词在 pos 时的状态：待唱、正唱、唱过。
func (s *Shell) npStageWord(c *ui.Context, word LyricWord, sh stageWordShape, pos time.Duration, f float32, accent ui.Color) {
	white := ui.Hex("#ffffff")
	const lookahead = 80 * time.Millisecond
	start := word.At - lookahead
	end := word.At + max(word.Duration, 150*time.Millisecond)
	since := float32((pos - start).Seconds())
	after := float32((pos - end).Seconds())
	singing := float32(max(0.08, (end - word.At).Seconds()))

	// 待唱：小、偏、转、看不清。
	x := sh.x + float32(math.Sin(float64(sh.y)))*100
	y := sh.y + float32(math.Cos(float64(sh.x)))*50
	scale, rotate, opacity, blur := float32(0.5), sh.rotate+20, float32(0), float32(10)
	color := white.Alpha(0.5)
	glow := float32(0)
	if since > 0 {
		e := springStep(since)
		x, y = stageLerp(x, sh.x, e), stageLerp(y, sh.y, e)
		scale, rotate = stageLerp(0.5, sh.scale*1.4, e), stageLerp(sh.rotate+20, sh.rotate, e)
		opacity = stageClamp01(since / 0.1)
		blur = 10 * (1 - stageClamp01(since/0.2))
		color = white.Alpha(stageLerp(0.5, 1, stageClamp01(since/singing)))
		glow = stageClamp01(since / max(0.08, 0.3*singing))
	}
	if after > 0 {
		q := stageEaseOut(after / 0.5)
		scale = stageLerp(sh.scale*1.4, sh.scale, q)
		opacity = stageLerp(1, 0.82, q)
		rotate = sh.rotate + sh.drift*stageClamp01(after/5)
		color = white.Alpha(stageLerp(1, 0.5, stageEaseOut(after/0.8)))
		glow = 1 - stageClamp01(after/0.9)
	}
	box := ui.Box(c).MarginEnd(sh.margin).Translate(x, y).Rotate(rotate).Scale(scale, scale).Opacity(opacity)
	box.Children(func() {
		body := ui.Text(c, word.Text).FontSize(f).FontWeight(800).NoWrap().TextColor(color)
		if blur > 0.3 {
			body.Blur(blur)
		}
		if glow > 0.01 {
			ui.Text(c, word.Text).Absolute().Top(0).Left(0).FontSize(f).FontWeight(800).NoWrap().
				TextColor(accent.Alpha(0.85 * glow)).Blur(f * 0.2).PassThrough()
		}
	})
	if s.npSparks {
		npStageSparks(box, float32((pos - word.At).Seconds()), float64(word.At/time.Millisecond), sh.last, accent)
	}
}

// npStageSparks 是词落地时向外迸射的短线：accent 起、白热渐冷，随 time 变短变淡。
func npStageSparks(e ui.Element, since float32, seed float64, last bool, accent ui.Color) {
	const sparkTime = 0.6
	if since < 0 || since >= sparkTime {
		return
	}
	t := since / sparkTime
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		n, reach := 9, max(r.W, r.H)*0.75
		if last {
			n, reach = 16, reach*1.6
		}
		out := 1 - (1-t)*(1-t)*(1-t)
		fade := (1 - t) * (1 - t)
		color := accent.Mix(ui.Hex("#ffffff"), 0.6*(1-t))
		for i := 0; i < n; i++ {
			angle := 2 * math.Pi * (float64(i) + float64(stageRandom(seed, float64(i)))*0.7) / float64(n)
			dx, dy := float32(math.Cos(angle)), float32(math.Sin(angle))
			edge := r.W/2*0.7*npAbs32(dx) + r.H/2*0.7*npAbs32(dy)
			head := edge + reach*(0.55+0.45*stageRandom(seed, float64(i)+50))*out
			tail := max(edge, head-reach*0.3*(1-t))
			p.Line(cx+dx*tail, cy+dy*tail, cx+dx*head, cy+dy*head, 0.8+1.6*(1-t), color.Alpha(0.9*fade))
		}
	})
}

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
