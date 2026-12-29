package ui

// 律动页（Cloudy ui_stage.go / ui_stage_styles.go 的移植，AGPL-3.0）：
// 满屏巨幕歌词，三种逐词/逐字动画——流光（Folia 经典：词从四周弹入、发光、
// 落定后轻微漂移）、云阶（分行错落，每行从一侧滑入，词再弹入）、倾诉（断成
// 几段，字形随唱到而涨缩，其中一段倾斜）；火花跟随每个词落地向外迸射。
// 底部细条：左封面与歌曲信息、中播放控件、右时间，上方一条进度。

import (
	"math"
	"time"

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
	// Folia 移植的七种效果是整首歌的满屏构图、自带底部控件，直接接管整个律动页。
	switch npRhythmAt(s.npStageStyle).key {
	case "miro":
		s.npMiroPane(c, pos, accent, w, h, white)
		return
	case "claddagh":
		s.npCladdaghPane(c, pos, accent, w, h, white)
		return
	case "cadenza":
		s.npCadenzaPane(c, pos, accent, w, h, white)
		return
	case "cappella":
		s.npCappellaPane(c, pos, accent, w, h, white)
		return
	case "fume":
		s.npFumePane(c, pos, accent, w, h, white)
		return
	case "pendolo":
		s.npPendoloPane(c, pos, accent, w, h, white)
		return
	case "diorama":
		s.npDioramaPane(c, pos, accent, w, h, white)
		return
	}
	// 流光 / 云阶 / 倾诉：逐句大字 + 底部细条。
	s.ensureLyrics()
	ui.Box(c).Absolute().Left(0).Top(0).FillWidth().Height(h-140).
		Padding(40, max(float32(24), w*0.1)).Children(func() {
		s.npStageShow(c, pos, accent, w, h-140)
	})
	// 底部细条。
	ui.Column(c).Absolute().Left(0).Bottom(0).FillWidth().Padding(0, 40, 28, 40).Gap(10).Children(func() {
		ui.Box(c).FillWidth().Children(func() {
			s.scrubBar(c, pos, s.playerDuration()).FillWidth()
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
				if accentPlayButton(c, s.npPlaying(), 44, s.lang()).Clicked() {
					s.togglePlay()
				}
				if iconButtonColor(c, iconNext, "下一首", "下一首", white).Clicked() {
					s.nextSong()
				}
			})
			ui.Row(c).Grow(1).Basis(0).Justify(ui.End).Children(func() {
				ui.Text(c, formatClock(pos)+" / "+formatClock(s.playerDuration())).FontSize(12).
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
		ui.Text(c, s.lyricDoc.Lines[cur+1].Text).FontSize(14).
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
