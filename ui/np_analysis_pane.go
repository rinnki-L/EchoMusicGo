package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// npAnalysisPane 画分析页。
func (s *Shell) npAnalysisPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	pl, ok := s.npAnalyzer()
	if !ok {
		cloudyEmpty(c, "未接入播放器分析")
		return
	}
	now := c.Now()
	v := &s.an
	playing := pl.Playing()
	v.step(now, pl, s.nowPlaying.ID)
	// 停在本页才测；离开已由 nowPlayingView 关掉。
	if v.moving(playing) {
		c.After(16 * time.Millisecond)
	}
	padX := max(float32(40), w*0.05)
	ui.Column(c).FillWidth().FillHeight().Padding(8, padX, 20, padX).Gap(14).Children(func() {
		ui.Row(c).FillWidth().Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
			// 左卡：封面/唱片 + 正在播放 + 控件 + 进度 + 小频谱。
			ui.Column(c).Width(min(w*0.42, 520)).Gap(10).Children(func() {
				s.npAnCover(c, accent, v, pl, white)
				ui.Text(c, songTitle(s.nowPlaying)).FontSize(26).FontWeight(800).SingleLine()
				ui.Text(c, joinArtists(s.nowPlaying.Artists)).FontSize(15).TextColor(white.Alpha(0.7)).SingleLine()
				ui.Text(c, anSourceLabel(pl)).FontSize(12).TextColor(white.Alpha(0.55)).SingleLine()
				s.npTransport(c, white)
				s.npScrub(c, pos, accent, white)
				// 小频谱。
				ui.Box(c).FillWidth().Height(36).Draw(func(p *ui.Painter, r ui.Rect) {
					npMiniSpectrum(p, r, v, 1)
				})
			})
			// 右卡：频谱 / 瀑布 / 响度 / BPM / 调性 / 电平 / 读数。
			ui.Box(c).Grow(1).Basis(0).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					s.npAnSection(c, "立体声频谱", "左 ▲ · 右 ▼", 130, func(p *ui.Painter, r ui.Rect) {
						npStereo(p, r, v, accent)
					})
					s.npAnSection(c, "频谱瀑布", "近 6 秒", 70, func(p *ui.Painter, r ui.Rect) {
						npGram(p, r, v, accent)
					})
					s.npAnSection(c, "响度", "短期 LUFS · 近 30 秒", 74, func(p *ui.Painter, r ui.Rect) {
						npLoudness(p, r, v, accent)
					})
					ui.Row(c).FillWidth().Gap(24).Children(func() {
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, "速度").FontSize(11).FontWeight(700).TextColor(white.Alpha(0.6))
							if v.bpm > 0 {
								ui.Text(c, fmt.Sprintf("%d BPM", int(v.bpm+0.5))).FontSize(28).FontWeight(300).TextColor(white)
							} else {
								ui.Text(c, "测量中").FontSize(16).TextColor(white.Alpha(0.5))
							}
						})
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, "调性").FontSize(11).FontWeight(700).TextColor(white.Alpha(0.6))
							if v.key != "" {
								ui.Text(c, v.key).FontSize(22).FontWeight(400).TextColor(white)
							} else {
								ui.Text(c, "测量中").FontSize(16).TextColor(white.Alpha(0.5))
							}
						})
						ui.Column(c).Gap(4).Grow(1).Children(func() {
							npMeter(c, "左", v.lvL, v.holdL, white)
							npMeter(c, "右", v.lvR, v.holdR, white)
						})
					})
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						npReading(c, "短期响度", lufsVal(v.lufsS, v.lufsOK), white)
						npReading(c, "峰值 dB", peakVal(v.peak), white)
						npReading(c, "削波", fmt.Sprint(v.clips), white)
						npReading(c, "BPM", fmt.Sprintf("%d", int(v.bpm+0.5)), white)
					})
				})
			})
		})
		// 当前歌词。
		s.npAnLyric(c, pos, white)
	})
	// 暂停定格遮罩。
	if v.paused > 0.02 {
		ui.Box(c).Absolute().Left(0).Top(0).FillWidth().Height(h).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, ui.RGBA(18, 18, 22, 0.28*v.paused), 0)
		})
	}
}

// npAnCover 画封面与半出唱片。
func (s *Shell) npAnCover(c *ui.Context, accent ui.Color, v *npAnalysisView, pl npAnalyzer, white ui.Color) {
	size := float32(200)
	ui.Box(c).Width(size + 150).Height(size).Children(func() {
		// 唱片（半出封面右侧）。
		ui.Box(c).Absolute().Left(size*0.62).Top(0).Size(size*0.92, size*0.92).
			Draw(func(p *ui.Painter, r ui.Rect) {
				npRecord(p, r, accent, pl.Playing())
			})
		// 封面。
		ui.Box(c).Absolute().Left(0).Top(0).Children(func() {
			s.coverElem(c, s.nowPlaying.CoverURL, size, size, CoverCard)
		})
	})
}

// npAnSection 画带标题的分析小节。
func (s *Shell) npAnSection(c *ui.Context, title, note string, height float32, draw func(*ui.Painter, ui.Rect)) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, title).FontSize(11).FontWeight(700).LetterSpacing(1.2).TextColor(t.TextMuted)
			ui.Spacer(c).Grow(1)
			ui.Text(c, note).FontSize(10).TextColor(t.TextMuted)
		})
		ui.Box(c).FillWidth().Height(height).Draw(draw)
	})
}

// npAnLyric 画当前歌词。
func (s *Shell) npAnLyric(c *ui.Context, pos time.Duration, white ui.Color) {
	text := ""
	if s.lyricDoc != nil {
		if i := s.lyricIndexAt(pos); i >= 0 && i < len(s.lyricDoc.Lines) {
			text = s.convertText(s.lyricDoc.Lines[i].Text)
		}
	}
	if text == "" {
		return
	}
	ui.Text(c, text).FontSize(26).FontWeight(800).TextColor(white).SingleLine().TextAlign(ui.Center)
}

// npMeter 画一条电平条。
func npMeter(c *ui.Context, name string, fill, hold float32, white ui.Color) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).FontSize(10).TextColor(t.TextMuted).Width(24)
		ui.Box(c).Grow(1).Height(4).Radius(2).Background(white.Alpha(0.14)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * clamp01(fill), H: r.H}, white.Alpha(0.85), r.H/2)
				if hold > 0.01 {
					p.Fill(ui.Rect{X: r.X + r.W*clamp01(hold)*0.99, Y: r.Y - 2, W: 2, H: r.H + 4}, t.Accent, 0)
				}
			})
	})
}

// npReading 画一格读数。
func npReading(c *ui.Context, name, value string, white ui.Color) {
	t := c.Theme()
	ui.Column(c).Gap(1).Children(func() {
		ui.Text(c, value).FontSize(18).FontWeight(500).TextColor(white)
		ui.Text(c, name).FontSize(10).TextColor(t.TextMuted)
	})
}

func lufsVal(v float64, ok bool) string {
	if !ok {
		return "--"
	}
	return fmt.Sprintf("%.1f", v)
}
func peakVal(p float32) string {
	if p <= 0 {
		return "--"
	}
	return fmt.Sprintf("%.1f", min(0, 20*math.Log10(float64(p))))
}

// anSourceLabel 是音源信息一行。
func anSourceLabel(pl npAnalyzer) string {
	rate, bits := pl.SourceFormat()
	kind := "在线音源"
	parts := []string{kind}
	if rate > 0 {
		if bits > 0 {
			parts = append(parts, fmt.Sprintf("%.1f kHz · %d bit", float64(rate)/1000, bits))
		} else {
			parts = append(parts, fmt.Sprintf("%.1f kHz", float64(rate)/1000))
		}
	}
	if d := pl.Duration().Seconds(); d > 1 {
		parts = append(parts, fmt.Sprintf("%d:%02d", int(d)/60, int(d)%60))
	}
	out := parts[0]
	for _, p := range parts[1:] {
		out += " · " + p
	}
	return out
}
