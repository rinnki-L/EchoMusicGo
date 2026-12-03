package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/api/rankcatalog"
)

// ---------------- 每日推荐页 ----------------

// deckSpinState 转黑胶：角度与速度（Cloudy ui_daily.go:300-322）。
type deckSpinState struct {
	angle, speed float64
	to           float64
	last         time.Time
}

func (st *deckSpinState) step(now time.Time, to float64) bool {
	dt := now.Sub(st.last).Seconds()
	if st.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 60
	}
	st.last = now
	st.speed += (to - st.speed) * min(1, 2.2*dt)
	if math.Abs(to-st.speed) < 0.002 {
		st.speed = to
	}
	st.angle = math.Mod(st.angle+st.speed*dt*200, 360)
	return st.speed > 0
}

// deckQueueIs 报告 rows 是否就是当前队列。
func (s *Shell) deckQueueIs(rows []SearchRow) bool {
	if s.queue == nil || len(rows) == 0 {
		return false
	}
	q := s.queue.Items()
	if len(q) != len(rows) || len(q) == 0 {
		return false
	}
	return q[0].ID == rows[0].Song.ID && q[len(q)-1].ID == rows[len(rows)-1].Song.ID
}

// deckPlaying 报告 rows 在播放、以及是否正在响。
func (s *Shell) deckPlaying(rows []SearchRow) (ours, playing bool) {
	if !s.deckQueueIs(rows) {
		return false, false
	}
	return true, s.player != nil && s.player.Playing()
}

// deckDailyArtists 是「A、B、C 等 N 首」。
func deckDailyArtists(rows []SearchRow) string {
	var names []string
	seen := map[string]bool{}
	for _, r := range rows {
		n := strings.TrimSpace(r.Artists)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return fmt.Sprintf("今日 %d 首", len(rows))
	}
	return fmt.Sprintf("%s 等 %d 首", strings.Join(names, "、"), len(rows))
}

// deckDailyCard 是每日推荐页（Cloudy ui_daily.go:48-149 的移植）。
func (s *Shell) deckDailyCard(c *ui.Context, back bool) {
	rows := s.daily
	if len(rows) == 0 {
		return
	}
	white := ui.Hex("#ffffff")
	inner := s.deckInner(c)
	still := c.Preferences().ReduceMotion || s.motionLevel == motionOff
	var art *ui.Bitmap
	coverURL := rows[0].Song.CoverURL
	if coverURL != "" {
		art = s.covers.get(coverURL)
		if art == nil {
			s.covers.request(coverURL)
		}
	}
	var accent ui.Color
	if coverURL != "" {
		if col, ok := s.covers.accent(coverURL); ok {
			accent = col
		}
	}
	card := ui.ButtonBase(c.Key("deck-daily")).Height(deckDailyHeight).Radius(deckDailyRadius).
		FocusRing(false).Label("每日推荐").TextColor(white)
	hovered := card.Hovered() && !back
	s.deckGrip(card, deckDaily)
	ours, playing := s.deckPlaying(rows)

	deep, rich, glow := dailyColors(accent)
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	deep, rich, glow = card.AnimateColor("deep", deep, fade),
		card.AnimateColor("rich", rich, fade), card.AnimateColor("glow", glow, fade)
	card.Background(deep)
	lift := card.AnimateTo("lift", deckB2F(hovered), ui.Snappy)
	if s.deckFlat(deckDaily) {
		card.Shadow(0, 14+8*lift, 34+12*lift, -14, s.pal.cardShade)
	}
	sweep := float32(0)
	if hovered && !still {
		sweep = card.AnimateTo("sweep", 1, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	} else {
		card.Jump("sweep", 0)
	}

	out := float32(0)
	switch {
	case ours:
		out = 1
	case hovered:
		out = 0.6
	}
	out = card.AnimateTo("out", out, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.25}})
	turn := 0.0
	switch {
	case still, back:
	case playing:
		turn = 1
	case hovered:
		turn = 0.12
	}
	showStack, showPicks, showDay := inner >= 620, inner >= 1040, inner >= 900

	card.Children(func() {
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) {
				spin := &s.deck.spin
				spin.to = turn
				if spin.step(p.Now(), turn) {
					p.AnimationFrame()
				}
				cx := r.X + r.W - deckDailyPadX - 12 - deckSmallCover/2
				if showStack {
					cx = r.X + r.W - deckDailyPadX - deckStackWidth + deckSleeveLeft + deckSleeveSize/2 + deckRecordOut(out)
				}
				paintDeckDailyBackdrop(p, r, art, deep, rich, glow, cx, float32(spin.angle), sweep)
				if showDay {
					now := c.Now()
					p.Clip(r, deckDailyRadius, func() {
						p.Text(r.X+deckDailyPadX+300, r.Y+r.H*0.22+180,
							fmt.Sprintf("%d", now.Day()), 240, white.Alpha(0.055))
					})
				}
			})
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Padding(0, deckDailyPadX).Gap(28).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
				note := "每天更新"
				if !s.loggedIn {
					note = "登录后为你专属生成"
				}
				now := c.Now()
				ui.Textf(c, "%d月%d日 %s · %s", int(now.Month()), now.Day(), weekdayCN(now), note).
					FontSize(12).FontWeight(600).LetterSpacing(0.3).TextColor(white.Alpha(0.66)).MaxLines(1)
				ui.Text(c, "每日推荐").FontSize(32).FontWeight(800).
					LetterSpacing(-0.8).LineHeight(1.15)
				ui.Text(c, deckDailyArtists(rows)).FontSize(13).TextColor(white.Alpha(0.8)).MaxLines(1)
				ui.Row(c).Gap(10).Margin(12, 0, 0, 0).Children(func() {
					label := "播放"
					icon := iconPlay
					switch {
					case playing && card.Hovered():
						label, icon = "暂停播放", iconPause
					case playing:
						label = "正在播放"
					case ours:
						label = "继续播放"
					}
					if deckPill(c.Key("deck-play"), icon, label, white, ui.Hex("#1d1d1f")).Clicked() {
						if ours && s.player != nil {
							if playing {
								s.player.Pause()
							} else {
								s.player.Play()
							}
						} else {
							s.playRows(rows, 0)
						}
					}
				})
			})
			if showPicks {
				s.deckPicks(c, rows, ours, playing)
			}
			switch {
			case showStack:
				s.deckStack(c, rows, hovered && !still, out)
			case inner >= deckSmallMin:
				s.deckCoverArt(c, "deck-small", coverURL, iconNote, hovered && !still, deckSmallCover)
			}
		})
	})
	if s.deckClicked(card.Clicked()) {
		s.navigate(pageDaily)
	}
}

// deckRecordOut 是黑胶比封套中心向右露出的距离。
func deckRecordOut(out float32) float32 { return 30 + 46*out }

// deckPicks 是卡片里的前三首，点一首从它开始播。
func (s *Shell) deckPicks(c *ui.Context, rows []SearchRow, ours, playing bool) {
	white := ui.Hex("#ffffff")
	cur := s.currentSongID()
	ui.Column(c.Key("deck-picks")).Width(236).Shrink(0).Gap(2).Children(func() {
		for i := range rows {
			if i >= 3 {
				break
			}
			idx := i
			row := rows[i]
			current := ours && cur != "" && cur == row.Song.ID
			r := ui.ButtonBase(c.Key(row.Song.ID)).Row().Gap(12).Padding(7, 12).Radius(14).
				AlignItems(ui.Center).FocusRing(false).Label(row.Title)
			bg := white.Alpha(0)
			if r.Hovered() {
				bg = white.Alpha(0.1)
			}
			r.Background(r.AnimateColor("bg", bg, motionAnim(motionHover)))
			r.Children(func() {
				markIcon := (*ui.SVG)(nil)
				if current && playing {
					markIcon = iconPause
				} else if current || r.Hovered() {
					markIcon = iconPlay
				}
				ui.Box(c).Size(24, 24).Radius(999).Center().
					Background(white.Alpha(0.14)).Children(func() {
					if markIcon != nil {
						ui.Icon(c, markIcon).Size(11, 11).TextColor(white)
					} else {
						ui.Textf(c, "%02d", idx+1).FontSize(11).FontWeight(700).
							FontFeatures("tnum").TextColor(white.Alpha(0.45))
					}
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, row.Title).FontSize(13).FontWeight(600).MaxLines(1)
					ui.Text(c, row.Artists).FontSize(11.5).TextColor(white.Alpha(0.6)).MaxLines(1)
				})
			})
			if r.Clicked() {
				if current && s.player != nil {
					if playing {
						s.player.Pause()
					} else {
						s.player.Play()
					}
				} else {
					s.playRows(rows, idx)
				}
			}
		}
	})
}

// deckStack 是右侧封套 + 后面两张封面 + 露出的黑胶。
func (s *Shell) deckStack(c *ui.Context, rows []SearchRow, fanned bool, out float32) {
	white := ui.Hex("#ffffff")
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}
	ui.Box(c.Key("deck-stack")).Size(deckStackWidth, deckSleeveSize).Shrink(0).Children(func() {
		for i := min(2, len(rows)-1); i >= 1; i-- {
			size := float32(deckSleeveSize - 18*i)
			pose := ui.Pose{Rotate: -5 * float32(i), Y: 2}
			if fanned {
				pose = ui.Pose{Rotate: -9 * float32(i), X: -10 * float32(i), Y: -2}
			}
			cov := ui.Box(c.Key(i)).Absolute().Left(deckSleeveLeft-30*float32(i)).
				Top((deckSleeveSize-size)/2).Size(size, size).Radius(14).
				Opacity(1-0.12*float32(i)).Shadow(0, 10, 22, -6, ui.RGBA(0, 0, 0, 0.45))
			cov.AnimatePose(pose, spring)
			cov.Children(func() { s.deckCoverFill(c, rows[i].Song.CoverURL, 240, 14) })
		}
		mid := float32(deckSleeveLeft + deckSleeveSize/2)
		ui.Box(c.Key("deck-record")).Absolute().
			Left(mid+deckRecordOut(out)-deckRecordSize/2).Top((deckSleeveSize-deckRecordSize)/2).
			Size(deckRecordSize, deckRecordSize).Radius(deckRecordSize/2).
			Shadow(0, 8, 20, -4, ui.RGBA(0, 0, 0, 0.5)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				spin := &s.deck.spin
				if spin.step(p.Now(), spin.to) {
					p.AnimationFrame()
				}
				var label *ui.Bitmap
				if len(rows) > 0 {
					label = s.covers.get(rows[0].Song.CoverURL)
				}
				paintVinyl(p, r, label, float32(spin.angle))
			})
		sleeve := ui.Box(c.Key("deck-sleeve")).Absolute().Left(deckSleeveLeft).Top(0).
			Size(deckSleeveSize, deckSleeveSize).Radius(14).
			Shadow(0, 16, 30, -8, ui.RGBA(0, 0, 0, 0.5))
		sleeve.AnimatePose(ui.Pose{Rotate: -2 * deckB2F(fanned), Y: -3 * deckB2F(fanned)}, spring)
		sleeve.Children(func() {
			s.deckCoverFill(c, rows[0].Song.CoverURL, 400, 14)
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(14).PassThrough().
				Border(1, white.Alpha(0.14)).
				LinearGradient(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
					{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.42},
					{Color: ui.RGBA(0, 0, 0, 0), At: 0.7}, {Color: ui.RGBA(0, 0, 0, 0.18), At: 1},
				}})
		})
	})
}

// paintDeckDailyBackdrop 是每日推荐卡的背景（Cloudy ui_daily.go:246-288）。
func paintDeckDailyBackdrop(p *ui.Painter, r ui.Rect, bm *ui.Bitmap,
	deep, rich, glow ui.Color, cx, angle, sweep float32) {
	white := ui.Hex("#ffffff")
	cy := r.Y + r.H/2
	p.Clip(r, deckDailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 100, Oklab: true, Stops: []ui.GradientStop{
			{Color: deep, At: 0.1}, {Color: rich, At: 0.85}, {Color: rich.Mix(deep, 0.3), At: 1},
		}}, 0)
		if bm != nil {
			p.ImageRegion(bm, ui.Rect{W: 48, H: 48}, r, ui.ImageOptions{Tint: white.Alpha(0.28)})
		}
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0}, {Color: deep.Alpha(0), At: 0.6},
		}}, 0)
		p.Shadow(ui.Rect{X: cx - 60, Y: cy - 60, W: 120, H: 120}, 60, 0, 0, 140, 30, glow.Alpha(0.32))
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0,
			white.Alpha(0.08))
		const gap = 18
		off := float32(math.Round(float64(angle/360*gap*p.Scale()))) / p.Scale()
		for rr := float32(deckRecordSize/2+6) + off; rr < r.W; rr += gap {
			a := 0.05 * (1 - (rr-deckRecordSize/2)/(r.H*1.6))
			if a <= 0.004 {
				break
			}
			a *= min(1, (rr-deckRecordSize/2-6)/gap)
			p.Stroke(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), rr, 1)
		}
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	p.Stroke(r, white.Alpha(0.1), deckDailyRadius, 1)
}

// paintVinyl 画一张黑胶，标签随角度转（Cloudy ui_daily.go:492-522）。
func paintVinyl(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	white := ui.Hex("#ffffff")
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, ui.Hex("#0e0e10"), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Stroke(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), rr, 0.7)
	}
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.13), At: 0.08},
		{Color: white.Alpha(0), At: 0.2}, {Color: white.Alpha(0), At: 0.5},
		{Color: white.Alpha(0.13), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, d/2)
	p.Stroke(r, white.Alpha(0.1), d/2, 1)
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, ui.Hex("#d8262d"), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle), cx, cy, func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	p.Stroke(label, ui.RGBA(0, 0, 0, 0.35), lr, 1.5)
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, ui.Hex("#0e0e10"), 2.5)
}

// ---------------- 为你推荐页 ----------------

// deckPickCard 是 home_discover 的「为你推荐」页：可播放、可换一批。
func (s *Shell) deckPickCard(c *ui.Context, back bool) {
	rows := s.homeRows
	if len(rows) == 0 {
		return
	}
	white := ui.Hex("#ffffff")
	cover := rows[0].Song.CoverURL
	ours, playing := s.deckPlaying(rows)
	inner := s.deckInner(c)
	s.deckSheet(c, deckPick, back, cover, func() { s.playRows(rows, 0) }, func() {
		deckLabel(c, iconSparkles, "为你推荐 · 每日挑选")
		deckTitle(c, "根据你的口味推荐")
		ui.Text(c, deckDailyArtists(rows)).FontSize(13).TextColor(white.Alpha(0.8)).MaxLines(1)
		ui.Row(c).Gap(10).Margin(12, 0, 0, 0).Children(func() {
			label := "播放"
			icon := iconPlay
			switch {
			case playing:
				label, icon = "暂停播放", iconPause
			case ours:
				label = "继续播放"
			}
			if deckPill(c.Key("deck-pick-play"), icon, label, white, ui.Hex("#1d1d1f")).Clicked() {
				if ours && s.player != nil {
					if playing {
						s.player.Pause()
					} else {
						s.player.Play()
					}
				} else {
					s.playRows(rows, 0)
				}
			}
			label = "换一批"
			if s.homeAppending {
				label = "正在换一批…"
			}
			if deckPill(c.Key("deck-pick-more"), iconRefresh, label, white.Alpha(0.16), white).
				Disabled(s.homeAppending).Clicked() {
				s.appendHomeRecommendations()
			}
		})
		if s.homeNote != "" {
			ui.Text(c, s.homeNote).FontSize(11.5).TextColor(white.Alpha(0.66)).MaxLines(1)
		}
	}, func(hovered bool) {
		switch {
		case inner >= 1040:
			ui.Column(c.Key("deck-pick-picks")).Width(236).Shrink(0).Gap(2).Children(func() {
				for i := 0; i < min(3, len(rows)); i++ {
					idx := i
					row := rows[i]
					r := ui.ButtonBase(c.Key("pick-"+row.Song.ID)).Row().Gap(12).Padding(7, 12).
						Radius(14).AlignItems(ui.Center).FocusRing(false).Label(row.Title)
					bg := white.Alpha(0)
					if r.Hovered() {
						bg = white.Alpha(0.1)
					}
					r.Background(r.AnimateColor("bg", bg, motionAnim(motionHover)))
					r.Children(func() {
						ui.Box(c).Size(24, 24).Radius(999).Center().Background(white.Alpha(0.14)).
							Children(func() {
								ui.Textf(c, "%02d", idx+1).FontSize(11).TextColor(white.Alpha(0.6))
							})
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
							ui.Text(c, row.Title).FontSize(13).FontWeight(600).MaxLines(1)
							ui.Text(c, row.Artists).FontSize(11.5).TextColor(white.Alpha(0.6)).MaxLines(1)
						})
					})
					if r.Clicked() {
						s.playRows(rows, idx)
					}
				}
			})
		case inner >= 620:
			s.deckCoverArt(c, "deck-pick-cover", cover, iconSparkles, hovered, 150)
		case inner >= deckSmallMin:
			s.deckCoverArt(c, "deck-pick-small", cover, iconSparkles, hovered, deckSmallCover)
		}
	})
}

// ---------------- 官方榜单页 ----------------

// deckChartsCard 是排行榜摘要页：榜首 + 其它榜单小封面。
func (s *Shell) deckChartsCard(c *ui.Context, back bool) {
	if len(s.ranks) == 0 {
		return
	}
	white := ui.Hex("#ffffff")
	first := s.ranks[0]
	inner := s.deckInner(c)
	s.deckSheet(c, deckCharts, back, first.CoverURL, func() { s.navigate(pageCharts) }, func() {
		deckLabel(c, iconCharts, "官方榜单 · 每日更新")
		deckTitle(c, first.Title)
		sub := first.Description
		if sub == "" {
			sub = fmt.Sprintf("共 %d 个榜单，点开查看完整曲目", len(s.ranks))
		}
		ui.Text(c, sub).FontSize(13).TextColor(white.Alpha(0.8)).MaxLines(1)
		ui.Row(c).Gap(10).Margin(12, 0, 0, 0).Children(func() {
			if deckPill(c.Key("deck-charts-open"), iconCharts, "查看全部", white, ui.Hex("#1d1d1f")).Clicked() {
				s.navigate(pageCharts)
			}
			if deckPill(c.Key("deck-charts-play"), iconPlay, "播放榜首", white.Alpha(0.16), white).Clicked() {
				s.playRankPreview(first, 0)
			}
		})
	}, func(hovered bool) {
		if inner >= 1040 && len(s.ranks) > 1 {
			ui.Row(c.Key("deck-more-charts")).Gap(14).Shrink(0).Children(func() {
				for _, rank := range s.ranks[1:min(5, len(s.ranks))] {
					r := rank
					b := ui.ButtonBase(c.Key("deck-rank-" + rankKey(r))).
						Column().Width(72).Gap(6).AlignItems(ui.Center).FocusRing(false).Label(r.Title)
					if b.Clicked() {
						s.openRank(r)
					}
					up := b.AnimateTo("up", deckB2F(b.Hovered()), ui.Snappy)
					b.Children(func() {
						ui.Box(c).Size(72, 72).Radius(14).
							Shadow(0, 8, 18, -6, ui.RGBA(0, 0, 0, 0.4)).Translate(0, -3*up).
							Children(func() { s.deckCoverFill(c, r.CoverURL, 200, 14) })
						ui.Text(c, r.Title).FontSize(11.5).FontWeight(600).
							TextColor(white.Alpha(0.7 + 0.3*up)).SingleLine().MaxLines(1)
					})
				}
			})
		} else if inner >= 620 {
			s.deckCoverArt(c, "deck-charts-cover", first.CoverURL, iconCharts, hovered, 150)
		} else if inner >= deckSmallMin {
			s.deckCoverArt(c, "deck-charts-small", first.CoverURL, iconCharts, hovered, deckSmallCover)
		}
	})
}

// ---------------- 私人 FM 页 ----------------

// deckFMCard 是私人 FM 的摘要页：当前曲目（已取过批时）或开始收听。
func (s *Shell) deckFMCard(c *ui.Context, back bool) {
	white := ui.Hex("#ffffff")
	inner := s.deckInner(c)
	var track *FMTrack
	if s.fmIndex >= 0 && s.fmIndex < len(s.fmTracks) {
		track = &s.fmTracks[s.fmIndex]
	}
	cover := ""
	if track != nil {
		cover = track.Song.CoverURL
	}
	s.deckSheet(c, deckFM, back, cover, func() { s.navigate(pagePersonalFM) }, func() {
		deckLabel(c, iconFM, "私人 FM")
		if track == nil {
			deckTitle(c, "听见更多好音乐")
			ui.Text(c, "根据你的口味，一首接一首，不停推荐").FontSize(13).
				TextColor(white.Alpha(0.8)).MaxLines(1)
			ui.Row(c).Gap(10).Margin(12, 0, 0, 0).Children(func() {
				if deckPill(c.Key("deck-fm-start"), iconPlay, "开始收听", white, ui.Hex("#1d1d1f")).Clicked() {
					s.navigate(pagePersonalFM)
				}
			})
			return
		}
		deckTitle(c, songTitle(track.Song))
		ui.Text(c, artistsOf(track.Song)).FontSize(13).TextColor(white.Alpha(0.8)).MaxLines(1)
		ui.Row(c).Gap(12).AlignItems(ui.Center).Margin(12, 0, 0, 0).Children(func() {
			icon, label := iconPlay, "播放"
			if s.player != nil && s.player.Playing() {
				icon, label = iconPause, "暂停"
			}
			if deckPill(c.Key("deck-fm-play"), icon, label, white, ui.Hex("#1d1d1f")).Clicked() {
				if s.player != nil {
					if s.player.Playing() {
						s.player.Pause()
					} else {
						s.player.Play()
					}
				}
			}
			if iconButtonColor(c.Key("deck-fm-next"), iconNext, "下一首", "下一首", white.Alpha(0.85)).Clicked() {
				s.fmNext()
			}
		})
	}, func(hovered bool) {
		switch {
		case inner >= 620:
			s.deckCoverArt(c, "deck-fm-cover", cover, iconFM, hovered, 150)
		case inner >= deckSmallMin:
			s.deckCoverArt(c, "deck-fm-small", cover, iconFM, hovered, deckSmallCover)
		}
	})
}

// deckPill 是台历卡片上的胶囊按钮（Cloudy ui_daily.go:350-403）。
func deckPill(c *ui.Context, icon *ui.SVG, label string, fill, ink ui.Color) ui.Element {
	b := ui.ButtonBase(c).Height(38).PaddingX(20).Gap(8).Radius(999).
		AlignItems(ui.Center).TextColor(ink).Label(label).
		Shadow(0, 6, 16, -6, ui.RGBA(0, 0, 0, 0.35))
	hover := fill.Mix(ui.Hex("#ffffff"), 0.10)
	b.Background(b.AnimateColor("bg", pickColor(b.Hovered(), hover, fill), motionAnim(motionHover)))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.95
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(ink)
		}
		ui.Text(c, label).FontSize(14).FontWeight(650).TextColor(ink).SingleLine()
	})
	return b
}

func pickColor(on bool, a, b ui.Color) ui.Color {
	if on {
		return a
	}
	return b
}

// weekdayCN 返回中文星期，与首页问候同一口径。
func weekdayCN(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

// rankKey 把榜单 ID 变成稳定的元素 key。
func rankKey(r rankcatalog.Rank) string {
	if r.ID == nil {
		return "0"
	}
	return fmt.Sprint(*r.ID)
}
