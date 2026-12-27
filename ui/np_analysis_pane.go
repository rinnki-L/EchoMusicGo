package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// npAnalysisPane 按 Cloudy 的固定构图（1280×1036，整幅缩放）画分析页。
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
	if v.moving(playing) {
		c.After(16 * time.Millisecond)
	}

	H := max(float32(200), h-96) // 96 是顶栏，本页从它下面开始
	top := float32(10)
	scale, tall := analysisScale(w, H, top)
	fl := anFloor(scale)
	W := max(float32(anW), min(float32(anWMost), (w-96)/scale))
	textW, _, _ := anCols(W)
	x0 := (w - W*scale) / 2
	y0 := top + max(0, (H-top-tall*scale)/2)
	S := func(x float32) float32 { return x * scale }

	ui.Box(c.Key("np-analysis")).Absolute().Left(x0).Top(y0).Width(S(W)).Height(S(tall)).Children(func() {
		// 上卡：封面/唱片 + 正在播放 + 控件 + 进度 + 小频谱。
		info := ui.Box(c.Key("an-info")).Absolute().Left(0).Top(S(anInfoY)).Width(S(W)).Height(S(anInfoH))
		info.Draw(func(p *ui.Painter, r ui.Rect) {
			v.step(p.Now(), pl, s.nowPlaying.ID)
			anCard(p, r, scale)
		})

		// 唱片先画、封面后画：封面遮住唱片左半边。
		bmp := s.coverBitmap(s.nowPlaying.CoverURL)
		ui.Box(c.Key("an-record")).Absolute().Left(S(anSleeveX + anRecX)).Top(S(anRecY)).
			Width(S(anRecD)).Height(S(anRecD)).Draw(func(p *ui.Painter, r ui.Rect) {
			v.record(p, r, bmp, pl.Playing(), scale)
		})
		ui.Box(c.Key("an-cover")).Absolute().Left(S(anSleeveX)).Top(0).
			Width(S(anCover)).Height(S(anCover)).Children(func() {
			ui.Box(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().
				Draw(func(p *ui.Painter, r ui.Rect) {
					p.Shadow(r, S(22), 0, S(16), S(40), 0, ui.RGBA(0, 0, 0, 0.42))
				})
			s.coverElem(c, s.nowPlaying.CoverURL, S(anCover), S(anCover), CoverCard)
		})

		// 正在播放：三根跳动的竖条 + 标签 + 音源 chips，下面是标题/歌手/专辑。
		ui.Column(c.Key("an-whats")).Absolute().Left(S(anTextX)).Top(S(anInfoY + 42)).
			Width(S(textW)).Gap(S(6)).Children(func() {
			ui.Row(c).FillWidth().Height(S(24)).AlignItems(ui.Center).Gap(S(8)).Children(func() {
				ui.Box(c).Width(S(12)).Height(S(12)).Draw(func(p *ui.Painter, r ui.Rect) {
					for i, hh := range [3]float32{0.55, 1, 0.75} {
						bw := r.W / 5
						p.Fill(ui.Rect{X: r.X + float32(i)*bw*2, Y: r.Y + r.H*(1-hh), W: bw, H: r.H * hh}, accent, 0)
					}
				})
				ui.Text(c, "正在播放").FontSize(max(13*fl, S(13))).FontWeight(700).
					LetterSpacing(S(2)).TextColor(white.Alpha(0.6))
				ui.Spacer(c).Grow(1)
				ui.Box(c.Key("an-source")).Width(S(textW) * 0.62).Height(S(24)).
					Draw(func(p *ui.Painter, r ui.Rect) {
						s.anSource(p, r, pl, scale)
					})
			})
			ui.Text(c, songTitle(s.nowPlaying)).FontSize(S(40)).FontWeight(800).SingleLine()
			ui.Text(c, joinArtists(s.nowPlaying.Artists)).FontSize(S(22)).TextColor(white.Alpha(0.85)).SingleLine()
			if s.nowPlaying.AlbumTitle != nil && *s.nowPlaying.AlbumTitle != "" {
				ui.Text(c, *s.nowPlaying.AlbumTitle).FontSize(S(16)).TextColor(white.Alpha(0.5)).SingleLine()
			}
		})

		// 控件（上一首/播放/下一首，另保留播放模式），固定在上卡左下。
		icon := min(max(25*fl, S(25)), S(150)/3.6)
		ui.Row(c.Key("an-transport")).Absolute().Left(S(anTextX - 8)).Top(S(anInfoY+236) - icon).
			Height(2 * icon).Gap(S(6)).AlignItems(ui.Center).Children(func() {
			if iconButtonColor(c, playModeIcon(s.currentPlayMode()), playModeLabel(s.currentPlayMode()), "切换播放模式", white.Alpha(0.8)).Clicked() {
				s.cyclePlayMode()
			}
			if iconButtonColor(c, iconPrev, "上一首", "上一首", white.Alpha(0.85)).Clicked() {
				s.prevSong()
			}
			if accentPlayButton(c, pl.Playing(), icon*1.15, s.lang()).Clicked() {
				s.togglePlay()
			}
			if iconButtonColor(c, iconNext, "下一首", "下一首", white.Alpha(0.85)).Clicked() {
				s.nextSong()
			}
		})

		// 进度与时间，下面是小频谱。
		ui.Box(c.Key("an-progress")).Absolute().Left(S(anTextX)).Top(S(anInfoY + 276)).
			Width(S(textW)).Height(S(24)).Children(func() {
			s.npAnScrub(c, pos, accent, white, scale, fl)
		})
		ui.Box(c.Key("an-mini")).Absolute().Left(S(anTextX)).Top(S(anInfoY + 308)).
			Width(S(textW)).Height(S(28)).Draw(func(p *ui.Painter, r ui.Rect) {
			npMiniSpectrum(p, r, v, scale)
		})

		// 下卡：全部分析。
		card := ui.Box(c.Key("an-card")).Absolute().Left(0).Top(S(anCardY)).Width(S(W)).Height(S(anCardH))
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			v.step(p.Now(), pl, s.nowPlaying.ID)
			anCard(p, r, scale)
			s.anDraw(p, r, scale, W, accent)
		})
		card.Children(func() {
			s.anHints(c, card, scale, W)
		})

		// 够高时在两卡下显示歌词；紧凑构图让位（歌词页已有歌词）。
		if tall < anH {
			return
		}
		ui.Box(c.Key("an-lyrics")).Absolute().Left(S(48)).Top(S(anLyricY)).
			Width(S(W - 96)).Height(S(anH - anLyricY)).PassThrough().Children(func() {
			s.npAnLyric(c, pos, scale, white)
		})
	})
}

// coverBitmap 取封面已解码的位图（未命中返回 nil，由 coverElem 触发加载）。
func (s *Shell) coverBitmap(url string) *ui.Bitmap {
	if s.covers == nil {
		return nil
	}
	return s.covers.get(url)
}

// npAnScrub 是缩放后的进度条：时间 + 可拖动滑轨。
func (s *Shell) npAnScrub(c *ui.Context, pos time.Duration, accent, white ui.Color, scale, fl float32) {
	dur := s.playerDuration()
	size := max(13*fl, 13*scale)
	ui.Row(c).FillWidth().Gap(8 * scale).AlignItems(ui.Center).Children(func() {
		ui.Text(c, formatClock(s.scrubShown(pos))).FontSize(size).TextColor(white.Alpha(0.6))
		s.scrubBar(c, pos, dur).Grow(1)
		ui.Text(c, formatClock(dur)).FontSize(size).TextColor(white.Alpha(0.6))
	})
}

// npAnLyric 画当前歌词与下一句（窗口够高时）。
func (s *Shell) npAnLyric(c *ui.Context, pos time.Duration, scale float32, white ui.Color) {
	main, next := s.anLyricPair(pos)
	if main == "" {
		return
	}
	ui.Column(c).FillWidth().Gap(8 * scale).AlignItems(ui.Center).Children(func() {
		ui.Text(c, main).FontSize(36 * scale).FontWeight(800).TextColor(white).
			SingleLine().TextAlign(ui.Center)
		if next != "" {
			ui.Text(c, next).FontSize(16 * scale).FontWeight(500).TextColor(white.Alpha(0.45)).
				SingleLine().TextAlign(ui.Center)
		}
	})
}

// anLyricPair 返回当前行的简繁转换与下一行原文。
func (s *Shell) anLyricPair(pos time.Duration) (main, next string) {
	if s.lyricDoc == nil {
		return "", ""
	}
	if len(s.lyricDoc.Lines) == 0 {
		return "纯音乐，请欣赏", ""
	}
	i := s.lyricIndexAt(pos)
	if i < 0 || i >= len(s.lyricDoc.Lines) {
		return "", ""
	}
	main = s.lyricDoc.Lines[i].Text
	if i+1 < len(s.lyricDoc.Lines) {
		next = s.lyricDoc.Lines[i+1].Text
	}
	return main, next
}

// anHints 在下卡上铺透明提示框，指针停留时说明每个区块。指针不在卡片上时
// 一个提示框都不构建；在卡片上时只构建指针所在的那个区域，避免每帧无谓地
// 创建一批带 Tooltip 的元素。card 是下卡元素，用来取指针的卡片局部坐标
// （来自上一帧布局，本帧构建时读取）。
func (s *Shell) anHints(c *ui.Context, card ui.Element, scale, W float32) {
	px, py, over := card.PointerPosition()
	if !over {
		return
	}
	_, rc, lw := anCols(W)
	hit := func(x, y, w, h float32) bool {
		return px >= x*scale && px <= (x+w)*scale && py >= y*scale && py <= (y+h)*scale
	}
	box := func(key string, x, y, w, h float32, hint string) {
		ui.Box(c.Key(key)).Absolute().Left(x * scale).Top(y * scale).
			Width(w * scale).Height(h * scale).Tooltip(hint)
	}
	if hit(anLX, 26, lw, 168) {
		box("an-h-spec", anLX, 26, lw, 168, "立体声频谱：每根柱子是一段频率，向上是左声道、向下是右声道，横线是刚才的峰值，左边低音、右边高音")
	}
	if hit(anLX, 204, lw, 84) {
		box("an-h-gram", anLX, 204, lw, 84, "频谱瀑布：最近 6 秒的频谱从右往左流过，越亮越响，下面低音、上面高音")
	}
	if hit(anLX, 294, lw, 100) {
		box("an-h-loud", anLX, 294, lw, 100, "响度：最近 30 秒的短期响度（LUFS），虚线是从开始听到现在的平均响度")
	}
	if hit(rc, 26, 150, 80) {
		box("an-h-bpm", rc, 26, 150, 80, "速度：每分钟多少拍，从低音的节奏里估出来，圆点随拍子闪")
	}
	if hit(rc+165, 26, 150, 80) {
		box("an-h-key", rc+165, 26, 150, 80, "调性：从各个音出现得多少推测的调；转调、无调性或鼓为主的音乐会不准")
	}
	for i, m := range anMeterHints {
		x := rc
		y := float32(anMeterY+anMeterGap*i) - 14
		if hit(x, y, W-41-rc, 24) {
			box("an-h-m"+m.name, x, y, W-41-rc, 24, m.hint)
		}
	}
	for i, rd := range anReadHints {
		x := rc + anReadX[i%4]
		y := float32(anReadY + anReadGap*(i/4))
		if hit(x, y, 78, 46) {
			box("an-h-r"+rd.name, x, y, 78, 46, rd.hint)
		}
	}
}

// anSource 在 r 右对齐画音源 chips，放不下就少画。
func (s *Shell) anSource(p *ui.Painter, r ui.Rect, pl npAnalyzer, scale float32) {
	chips, more := s.anSourceChips(pl)
	if more {
		p.After(time.Second)
	}
	gap := 6 * scale
	spans := make([]ui.Span, 0, len(chips))
	var ws []float32
	total := -gap
	th := float32(0)
	for _, t := range chips {
		sp := ui.Span{Text: t, Size: max(12.5*anFloor(scale), 12.5*scale), Weight: 600,
			Color: ui.Hex("#ffffff").Alpha(0.78), Features: "tnum"}
		tw, h := p.MeasureText(r.W, sp)
		if total+gap+tw+16*scale > r.W {
			break
		}
		total += gap + tw + 16*scale
		spans, ws, th = append(spans, sp), append(ws, tw+16*scale), h
	}
	x := r.X + r.W - total
	for i, sp := range spans {
		b := ui.Rect{X: x, Y: r.Y + (r.H-th-8*scale)/2, W: ws[i], H: th + 8*scale}
		p.Fill(b, ui.Hex("#ffffff").Alpha(0.1), 6*scale)
		p.RichText(b.X+8*scale, b.Y+4*scale, r.W, sp)
		x += b.W + gap
	}
}
