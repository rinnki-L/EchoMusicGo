package ui

// 律动页（Cloudy ui_stage.go / ui_stage_styles.go 的移植，AGPL-3.0）：
// 满屏巨幕歌词，三种风格——流光（经典居中、逐字高亮 + 发光）、云阶（分行错落）、
// 倾诉（断成几段、一段倾斜）；火花开关在词句落地时向外迸射。底部细条：左封面
// 与歌曲信息、中播放控件、右时间，上方一条进度。

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// npStage 是律动页。
func (s *Shell) npStage(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	// 巨幕歌词区（占满、底部留给细条）。
	ui.Box(c).Absolute().Left(0).Top(0).FillWidth().Height(h-140).Padding(40, max(float32(24), w*0.1)).
		Children(func() {
			s.npStageLine(c, pos, accent, w, white)
			if s.npSparks && motionEnabled {
				npSparkLayer(c, w, h-140)
			}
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
			// 左：封面 + 信息。
			ui.Row(c).Grow(1).Basis(0).Gap(12).AlignItems(ui.Center).Children(func() {
				s.coverElem(c, s.nowPlaying.CoverURL, 44, 44, CoverMedia)
				ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, songTitle(s.nowPlaying)).FontSize(14).FontWeight(700).SingleLine().TextColor(white)
					ui.Text(c, joinArtists(s.nowPlaying.Artists)).FontSize(12).TextColor(white.Alpha(0.55)).SingleLine()
				})
			})
			// 中：播放控件。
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
			// 右：时间。
			ui.Row(c).Grow(1).Basis(0).Justify(ui.End).Children(func() {
				ui.Text(c, formatClock(pos)+" / "+formatClock(dur)).FontSize(12).
					TextColor(white.Alpha(0.55))
			})
		})
	})
}

// npStageLine 按风格画当前行。
func (s *Shell) npStageLine(c *ui.Context, pos time.Duration, accent ui.Color, w float32, white ui.Color) {
	f := min(float32(64), max(float32(36), w*0.045))
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "♪ 暂无歌词").FontSize(f * 0.5).FontWeight(700).TextColor(white.Alpha(0.4))
		})
		return
	}
	cur := s.lyricIndexAt(pos)
	if cur < 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "♪").FontSize(f).FontWeight(800).TextColor(white.Alpha(0.4))
		})
		return
	}
	line := s.lyricDoc.Lines[cur]
	sung, unsung := lyricLineSpans(line, pos)
	sung, unsung = s.convertText(sung), s.convertText(unsung)
	hasWords := len(line.Words) > 0
	full := s.convertText(line.Text)
	next := ""
	if cur+1 < len(s.lyricDoc.Lines) {
		next = s.convertText(s.lyricDoc.Lines[cur+1].Text)
	}
	switch s.npStageStyle {
	case 1: // 云阶：分行错落
		ui.Column(c).Grow(1).Center().Gap(8).AlignItems(ui.Center).Children(func() {
			rows := splitRunes(full, 9)
			for i, row := range rows {
				indent := float32(0)
				if i%2 == 1 {
					indent = 28
				}
				ui.Text(c, row).FontSize(f*0.8).FontWeight(800).TextColor(white).
					Translate(indent, 0)
			}
		})
	case 2: // 倾诉：断成几段，一段倾斜
		ui.Column(c).Grow(1).Center().Gap(14).AlignItems(ui.Center).Children(func() {
			parts := splitRunes(full, 12)
			for i, part := range parts {
				t := ui.Text(c, part).FontSize(f * 0.9).FontWeight(400).TextColor(white)
				if i == len(parts)-1 && len(parts) > 1 {
					t.Italic().TextColor(accent.Mix(white, 0.3))
				}
			}
		})
	default: // 流光：居中巨幕、逐字高亮 + 发光
		ui.Column(c).Grow(1).Center().AlignItems(ui.Center).Gap(12).Children(func() {
			var spans []ui.Span
			if hasWords {
				spans = []ui.Span{
					{Text: sung, Color: accent.Mix(white, 0.35), Weight: 800},
					{Text: unsung, Color: white, Weight: 800},
				}
			} else {
				spans = []ui.Span{{Text: full, Color: white, Weight: 800}}
			}
			ui.RichText(c, spans...).FontSize(f).FontWeight(800).LetterSpacing(-0.6).
				LineHeight(1.2).Wrap().MaxLines(3).TextShadow(0, 0, f*0.22, accent.Alpha(0.85))
			if next != "" {
				ui.Text(c, next).FontSize(18).FontWeight(600).TextColor(white.Alpha(0.7)).MaxLines(1)
			}
		})
	}
}

// splitRunes 把文本按每 n 个汉字断成若干段（保留顺序，尽量在空格处断）。
func splitRunes(s string, n int) []string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n || n <= 0 {
		return []string{string(r)}
	}
	var out []string
	for len(r) > 0 {
		take := min(n, len(r))
		// 优先在附近空格断。
		for i := take; i > take/2; i-- {
			if i < len(r) && r[i-1] == ' ' {
				take = i
				break
			}
		}
		out = append(out, strings.TrimSpace(string(r[:take])))
		r = r[take:]
	}
	return out
}

// npSparkLayer 是火花的简化版：从画面中心向外发散、按时间振荡的线段。
func npSparkLayer(c *ui.Context, w, h float32) {
	ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.AnimationFrameRate(30)
			t := float64(p.Now().UnixNano()) / 1e9
			col := ui.Hex("#ffffff").Alpha(0.4)
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			for i := 0; i < 11; i++ {
				a := float64(i)*0.571 + t*0.5
				reach := 70 + 110*math.Abs(math.Sin(t*1.2+float64(i)))
				p.Line(cx+float32(math.Cos(a)*40), cy+float32(math.Sin(a)*24),
					cx+float32(math.Cos(a)*reach), cy+float32(math.Sin(a)*reach*0.6), 1.5, col)
			}
		})
}
