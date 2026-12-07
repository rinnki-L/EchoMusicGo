package ui

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// homeDeck 是首页顶部的台历。
func (s *Shell) homeDeck(c *ui.Context) {
	pages := s.deckPages()
	if len(pages) == 0 {
		return
	}
	d := &s.deck
	order := s.deckOrder(pages)
	if d.flipping && !slices.Contains(pages, d.leaving) {
		d.flipping = false
	}
	if d.arrives && !slices.Contains(pages, d.arriving) {
		d.arrives = false
	}
	n := len(order)
	peeks := min(n-1, 2)
	tall := float32(deckDailyHeight)
	if n > 1 {
		tall += float32(peeks)*deckPeek + deckBoard
	}
	still := c.Preferences().ReduceMotion || s.motionLevel == motionOff
	settle := ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond}}
	origin := float32(deckHoleY) / deckDailyHeight
	reach := float32(deckDailyHeight - deckHoleY)

	// 卡片脚下的拖拽把手（MyGo 的 ButtonBase 拖拽会被按钮自身的命中吃掉，
	// 这里用一个 Draggable 把手读位移；视觉上仍是 Cloudy 的「把卡片往上拉」）。
	if n > 1 && !d.flipping {
		lift := clamp01(-d.pullOffset.Y / reach)
		if lift > d.pullMax {
			d.pullMax = lift
		}
		if lift > 0.002 {
			d.pulling, d.lift = true, lift
		} else if d.pulling && d.pullOffset.Y >= 0 {
			d.pulling, d.lift = false, 0
		}
	}

	// 首次几次，台历出现 1.4s 后自己抬一下并显示提示（不落盘，见文件头）。
	now := c.Now()
	if n > 1 && !d.nudgeAsked && s.deckHints < deckHints && !still {
		d.nudgeAsked = true
		d.nudgeAt = now
	}
	if !d.nudgeAt.IsZero() && !d.nudgeStarted && now.Sub(d.nudgeAt) >= 1400*time.Millisecond {
		d.nudgeStarted = true
		if !d.flipping && !d.pulling {
			d.nudging, d.hint = true, true
			d.nudgeUntil = now.Add(700 * time.Millisecond)
			d.hintUntil = now.Add(4700 * time.Millisecond)
			s.deckHints++
		}
	}
	if d.nudging && !now.Before(d.nudgeUntil) {
		d.nudging = false
	}
	if d.hint && !now.Before(d.hintUntil) {
		d.hint = false
	}

	var frontLift, leaveLift float32

	deck := ui.Box(c.Key("home-deck")).Height(tall)
	deck = s.entryEnter(c, deck, "home-deck")
	d.bounds = deck.Bounds()
	d.pointer = func() float32 {
		_, y, _ := deck.PointerPosition()
		return y
	}
	deck.Children(func() {
		// 最下面的板。
		if n > 1 {
			ui.Box(c.Key("deck-board")).Absolute().Top(float32(peeks)*deckPeek+deckBoard).
				Left(0).Right(deckTabW).Height(deckDailyHeight).
				Radius(deckDailyRadius).Background(s.pal.faint.Alpha(0.5)).
				Shadow(0, 8, 20, -10, s.pal.cardShade)
		}
		s.deckTabs(c, pages)

		// 前页下面的页，最远的先画。
		for depth := n - 1; depth >= 1; depth-- {
			pg := order[depth]
			if d.flipping && pg == d.leaving || depth > peeks {
				continue
			}
			sheet := ui.Box(c.Key(pg)).Absolute().Top(0).Left(0).Right(deckTabW).Height(deckDailyHeight).Clip()
			sheet.Jump("lift", 0)
			up := float32(0)
			if depth == 1 && d.pulling {
				up = d.raised
			}
			up = sheet.AnimateTo("up", up, ui.Animation{Duration: 120 * time.Millisecond})
			y := float32(depth)*deckPeek - deckPeek*up
			show := float32(1)
			if d.arrives && pg == d.arriving {
				if !d.arrived {
					sheet.Jump("show", 0)
					d.arrived = true
				}
				show = sheet.AnimateTo("show", 1, ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut})
				y += 10 * (1 - show)
				if show > 0.999 {
					d.arrives = false
				}
			} else {
				sheet.Jump("show", 1)
			}
			sheet.Translate(0, y).Opacity(show)
			sheet.Children(func() {
				s.deckPage(c, pg, true)
				deckHoles(c)
				deckShade(c, 0.32*(float32(depth)-up))
				deckEdge(c)
			})
		}

		// 前页。
		front := order[0]
		sheet := ui.Box(c.Key(front)).Absolute().Top(0).Left(0).Right(deckTabW).Height(deckDailyHeight).Clip()
		sheet.Jump("show", 1)
		lifted := d.stripHover && !d.stripCool && n > 1 && !d.flipping
		var lift float32
		switch {
		case d.pulling:
			lift = sheet.Jump("lift", d.lift)
		default:
			to := float32(0)
			switch {
			case lifted:
				to = deckHover
			case d.nudging:
				to = deckNudge
			}
			lift = sheet.AnimateTo("lift", to, settle)
		}
		frontLift = lift
		d.raised = lift
		rise := float32(0)
		if d.flipping {
			rise = deckPeek * (1 - clamp01(d.gone))
		} else {
			sheet.Jump("rise", 0)
		}
		dim := 0.32 * rise / deckPeek
		sheet.Translate(0, rise)
		if lift > 0.0005 {
			sheet.TransformOrigin(0.5, origin).RotateX(deckLift(lift)).Perspective(deckDepth)
		}
		sheet.Children(func() {
			s.deckPage(c, front, false)
			if n > 1 && !d.flipping {
				grip := ui.Box(c.Key("deck-grip")).Absolute().Left(200).Right(deckTabW + 40).
					Bottom(0).Height(52).Background(ui.RGBA(0, 0, 0, 0.002))
				grip.Draggable(&d.pullOffset, ui.DraggableOptions{
					Axis:   ui.Vertical,
					Rigid:  true,
					Bounds: &ui.Rect{Y: -reach, H: reach},
					Snap:   func(ui.Point) ui.Point { return ui.Point{} },
				})
				if _, _, ok := grip.DragEnded(); ok {
					if d.pullMax > 0.4 {
						d.flipNow = true
					}
					d.pulling, d.lift, d.pullMax = false, 0, 0
					c.AnimationFrame()
				}
			}
			deckHoles(c)
			deckShade(c, dim+0.3*lift)
			deckEdge(c)
		})

		// 抬起页面在下一页上投的影。
		ui.Box(c.Key("deck-cast")).Absolute().Top(0).Left(0).Right(deckTabW).Height(tall).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) {
				for _, l := range []float32{frontLift, leaveLift} {
					if l < 0.005 || l > 0.995 {
						continue
					}
					foot := r.Y + deckHoleY + reach*(1-l)
					deep := 0.34 * float32(math.Sin(float64(l)*math.Pi))
					band := 10 + 50*l
					p.Clip(ui.Rect{X: r.X, Y: foot, W: r.W, H: r.H - (foot - r.Y)}, 0, func() {
						p.FillGradient(ui.Rect{X: r.X, Y: foot, W: r.W, H: band},
							ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
								{Color: ui.RGBA(0, 0, 0, deep), At: 0},
								{Color: ui.RGBA(0, 0, 0, 0), At: 1},
							}}, 0)
					})
				}
			})

		// 脚下那条翻页条。
		d.stripHover = false
		if n > 1 && !d.flipping {
			strip := ui.ButtonBase(c.Key("deck-next")).Absolute().Left(0).Right(deckTabW).
				Top(deckDailyHeight - 6).Height(deckPeek + deckBoard + 6).
				FocusRing(false).Label("翻到下一页 " + deckName(order[1]))
			d.stripHover = strip.Hovered()
			if !d.stripHover {
				d.stripCool = false
			}
			if strip.Clicked() {
				d.flipNow = true
			}
			ink := strip.AnimateTo("ink", 0.62+0.38*deckB2F(d.stripHover), ui.Animation{Duration: 140 * time.Millisecond})
			at := slices.Index(pages, order[0]) + 1
			strip.Children(func() { deckStrip(c, order, at, ink) })
		}

		// 正在翻走的页。
		if d.flipping {
			pg := d.leaving
			leaf := ui.Box(c.Key(pg)).Absolute().Top(0).Left(0).Right(deckTabW).
				Height(deckDailyHeight).Clip().PassThrough()
			spring := deckSpring
			if d.targeting {
				spring = deckRiffle
			}
			l := min(1, leaf.AnimateTo("lift", 1.25, spring))
			leaveLift = l
			d.gone = l
			leaf.TransformOrigin(0.5, origin).RotateX(deckLift(l)).Perspective(deckDepth)
			leaf.Opacity(clamp01((0.97 - l) / 0.12))
			leaf.Children(func() {
				s.deckPage(c, pg, true)
				deckHoles(c)
				deckShade(c, 0.3*l)
				deckEdge(c)
			})
			if l >= 0.97 {
				d.flipping = false
				d.arriving, d.arrives, d.arrived = pg, true, false
				leaf.Jump("lift", 0)
				c.AnimationFrame()
			}
		}

		// 怎么翻页的提示。
		hint := ui.Box(c.Key("deck-hint")).Absolute().Top(tall + 10).Left(0).Right(deckTabW).
			PassThrough().AlignItems(ui.Center)
		shown := hint.AnimateTo("shown", deckB2F(d.hint && n > 1),
			ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut})
		if shown > 0.005 {
			hint.Opacity(shown).Translate(0, -6*(1-shown))
			hint.Children(func() {
				white := ui.Hex("#ffffff")
				ui.Row(c).Height(30).PaddingX(14).Gap(6).Radius(999).AlignItems(ui.Center).
					Background(ui.RGBA(24, 24, 28, 0.9)).TextColor(white).
					Shadow(0, 8, 20, -8, ui.RGBA(0, 0, 0, 0.4)).Children(func() {
					ui.Icon(c, iconArrowUp).Size(13, 13)
					ui.Text(c, "点下面这条、右边的书签，或把卡片往上拉，就能翻页").
						FontSize(12).FontWeight(600).SingleLine()
				})
			})
		}
	})

	d.pointer = nil
	d.let = false
	switch {
	case d.flipNow:
		d.flipNow = false
		s.deckNext(c, order)
	case d.backNow:
		d.backNow = false
		s.deckBack(c, order)
	}

	// 点书签时，逐页翻到目标。
	if d.targeting {
		switch {
		case !slices.Contains(pages, d.target), d.front == d.target && !d.flipping:
			d.targeting = false
		case !d.flipping && d.front != d.target:
			s.deckNext(c, order)
		}
	}
}

// deckPage 画台历的一页；back 表示它在另一页下面，静止且不接指针。
func (s *Shell) deckPage(c *ui.Context, pg deckPage, back bool) {
	switch pg {
	case deckDaily:
		s.deckDailyCard(c, back)
	case deckPick:
		s.deckPickCard(c, back)
	case deckCharts:
		s.deckChartsCard(c, back)
	case deckFM:
		s.deckFMCard(c, back)
	}
}

// deckTabs 是右侧书签：每页一个，前页最突出并最亮；点它翻到那一页。
func (s *Shell) deckTabs(c *ui.Context, pages []deckPage) {
	d := &s.deck
	white := ui.Hex("#ffffff")
	// 书签的命中区只占右侧页边距那 deckTabW 一条，与可见部分一致。
	// Cloudy 把书签画在前页下面、且宽 deckTabW+dailyRadius：多出的
	// dailyRadius 那截落在前页卡片矩形里，被卡片盖住看不见，却仍可点。
	// 本移植的前页整张是 ButtonBase（点它进详情页），于是落在那一截里的
	// 点击会被卡片吃掉，表现为「点书签却翻页/跳页」。这里把书签外层与
	// ButtonBase 都收窄到 deckTabW：命中区不再与前页重叠，可见观感不变
	//（彩色块仍用更宽的 Right(4-out) 子元素向左溢出，被卡片盖住）。
	ui.Column(c.Key("deck-tabs")).Absolute().Top(deckTabTop).Right(0).Width(deckTabW).
		Gap(deckTabGap).Children(func() {
		for _, pg := range pages {
			front := pg == d.front && !d.flipping || d.targeting && pg == d.target
			tab := ui.ButtonBase(c.Key(pg)).Height(deckTabH).Width(deckTabW).
				FocusRing(false).Label("翻到" + deckName(pg))
			hovered := tab.Hovered()
			out := tab.AnimateTo("out", deckB2F(front)*4+deckB2F(hovered)*3, ui.Snappy)
			lit := tab.AnimateTo("lit", 0.55+0.45*deckB2F(front || hovered),
				ui.Animation{Duration: 160 * time.Millisecond})
			tint := tab.AnimateColor("tint", s.deckTint(pg), ui.Animation{Duration: 600 * time.Millisecond})
			tab.Children(func() {
				ui.Column(c).Absolute().Top(0).Bottom(0).Right(4-out).Width(deckTabW+deckDailyRadius-4).
					Radius(8).Background(tint.Mix(ui.RGB(0, 0, 0), 0.35*(1-lit))).
					Shadow(0, 4, 10, -4, ui.RGBA(0, 0, 0, 0.3)).
					Padding(0, 0, 0, deckDailyRadius).AlignItems(ui.Center).Justify(ui.Center).
					TextColor(white.Alpha(0.5 + 0.5*lit)).Children(func() {
					if short := deckShort(pg); short == "FM" {
						ui.Text(c, short).FontSize(10).FontWeight(800).SingleLine()
					} else {
						for _, ch := range short {
							ui.Text(c, string(ch)).FontSize(10.5).FontWeight(700).LineHeight(1.1)
						}
					}
				})
			})
			if tab.Clicked() && !(pg == d.front && !d.flipping) {
				d.target, d.targeting = pg, true
				s.deckLearned()
			}
		}
	})
}

// deckStrip 是前页脚下那条：下一页的名字，以及第几页 / 共几页。
func deckStrip(c *ui.Context, order []deckPage, at int, ink float32) {
	white := ui.Hex("#ffffff")
	ui.Row(c).Absolute().Left(deckDailyPadX).Right(deckDailyPadX).Top(6).Height(deckPeek).
		AlignItems(ui.Center).TextColor(white.Alpha(ink)).Children(func() {
		ui.Box(c).Grow(1).Basis(0)
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconArrowUp).Size(11, 11)
			ui.Text(c, deckName(order[1])).FontSize(11).FontWeight(650).SingleLine()
		})
		ui.Row(c).Grow(1).Basis(0).Justify(ui.End).Children(func() {
			ui.Text(c, fmt.Sprintf("%d / %d", at, len(order))).FontSize(11).
				FontFeatures("tnum").SingleLine()
		})
	})
}

// deckShade 用黑色给一页压一层。
func deckShade(c *ui.Context, alpha float32) {
	if alpha <= 0.003 {
		return
	}
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(deckDailyRadius).
		PassThrough().Background(ui.RGBA(0, 0, 0, min(alpha, 0.9)))
}

// deckEdge 是页面脚边的切边高光，让同色页彼此分得开。
func deckEdge(c *ui.Context) {
	white := ui.Hex("#ffffff")
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Clip(ui.Rect{X: r.X, Y: r.Y + r.H - deckDailyRadius, W: r.W, H: deckDailyRadius}, 0, func() {
				p.Stroke(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1},
					white.Alpha(0.22), deckDailyRadius, 1)
			})
		})
}

// deckHoles 是页面顶部那排装订孔，翻页绕它转。
func deckHoles(c *ui.Context) {
	white := ui.Hex("#ffffff")
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(2 * deckHoleY).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			from := r.X + deckDailyRadius + 12
			span := r.W - 2*(deckDailyRadius+12)
			count := int(span/deckHoleGap) + 1
			gap := span / float32(max(1, count-1))
			y := r.Y + deckHoleY
			for i := 0; i < count; i++ {
				x := from + float32(i)*gap
				hole := ui.Rect{X: x - deckHoleR, Y: y - deckHoleR, W: 2 * deckHoleR, H: 2 * deckHoleR}
				p.Fill(hole, ui.RGBA(0, 0, 0, 0.55), deckHoleR)
				p.Clip(ui.Rect{X: hole.X - 1, Y: y, W: hole.W + 2, H: deckHoleR + 2}, 0, func() {
					p.Stroke(ui.Rect{X: hole.X - 0.5, Y: hole.Y - 0.5, W: hole.W + 1, H: hole.H + 1},
						white.Alpha(0.28), deckHoleR+0.5, 1)
				})
			}
		})
}

// deckClicked 报告卡片是否被点击（拉过之后松手不算点击）。
func (s *Shell) deckClicked(clicked bool) bool { return clicked && !s.deck.let }

// deckSheet 画一页通用卡片：左侧文字、右侧封面/列表，颜色跟封面走。
func (s *Shell) deckSheet(c *ui.Context, pg deckPage, back bool, cover string,
	open func(), words func(), side func(hovered bool)) {
	inner := s.deckInner(c)
	glows := true
	glowAt := float32(deckDailyPadX + 12 + 75)
	if inner < 620 {
		glowAt = deckDailyPadX + 12 + deckSmallCover/2
	}
	var art *ui.Bitmap
	if cover != "" {
		art = s.covers.get(cover)
		if art == nil {
			s.covers.request(cover)
		}
	}
	still := c.Preferences().ReduceMotion || s.motionLevel == motionOff
	white := ui.Hex("#ffffff")
	card := ui.ButtonBase(c.Key(pg)).Height(deckDailyHeight).Radius(deckDailyRadius).
		FocusRing(false).Label(deckName(pg)).TextColor(white)
	card = s.cardEnter(c, card, fmt.Sprintf("deck-%d", pg))
	hovered := card.Hovered() && !back
	s.deckGrip(card, pg)
	var accent ui.Color
	if cover != "" {
		if col, ok := s.covers.accent(cover); ok {
			accent = col
		}
	}
	deep, rich, glow := dailyColors(accent)
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	deep, rich, glow = card.AnimateColor("deep", deep, fade),
		card.AnimateColor("rich", rich, fade), card.AnimateColor("glow", glow, fade)
	card.Background(deep)
	lift := card.AnimateTo("lift", deckB2F(hovered), ui.Snappy)
	if s.deckFlat(pg) {
		card.Shadow(0, 14+8*lift, 34+12*lift, -14, s.pal.cardShade)
	}
	sweep := float32(0)
	if hovered && !still {
		sweep = card.AnimateTo("sweep", 1, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	} else {
		card.Jump("sweep", 0)
	}
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		paintDeckBackdrop(p, r, art, deep, rich, glow, glows,
			r.X+r.W-glowAt, r.Y+r.H/2, lift, sweep)
	})
	card.Children(func() {
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Padding(0, deckDailyPadX).Gap(28).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(words)
			side(hovered && !still)
		})
	})
	if open != nil && s.deckClicked(card.Clicked()) {
		open()
	}
}

// deckLabel / deckTitle 是页面上的小标签与大标题。
func deckLabel(c *ui.Context, icon *ui.SVG, words string) {
	white := ui.Hex("#ffffff")
	ui.Row(c).Gap(6).AlignItems(ui.Center).TextColor(white.Alpha(0.66)).Children(func() {
		ui.Icon(c, icon).Size(13, 13)
		ui.Text(c, words).FontSize(12).FontWeight(600).LetterSpacing(0.3).MaxLines(1)
	})
}

func deckTitle(c *ui.Context, words string) {
	ui.Text(c, words).FontSize(32).FontWeight(800).LetterSpacing(-0.8).
		LineHeight(1.15).MaxLines(1)
}

// deckCoverArt 是页面右侧的封面（无封面时用图标占位）。
func (s *Shell) deckCoverArt(c *ui.Context, key any, url string, icon *ui.SVG, hovered bool, size float32) {
	white := ui.Hex("#ffffff")
	box := ui.Box(c.Key(key)).Size(size, size).Shrink(0).Radius(14).
		Shadow(0, 10, 24, -6, ui.RGBA(0, 0, 0, 0.45)).Margin(0, 12, 0, 0)
	pose := ui.Pose{}
	if hovered {
		pose = ui.Pose{Y: -3, Scale: 1.03, Rotate: -1.5}
	}
	box.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}})
	box.Children(func() {
		if url == "" {
			ui.Box(c).Fill().Radius(14).Background(white.Alpha(0.12)).Center().Children(func() {
				ui.Icon(c, icon).Size(56, 56).TextColor(white.Alpha(0.8))
			})
			return
		}
		ui.Box(c).Fill().Radius(14).Children(func() { s.deckCoverFill(c, url, 400, 14) })
	})
}

// deckCoverFill 用封面填满父盒，缺图时显示淡色占位。
func (s *Shell) deckCoverFill(c *ui.Context, url string, px int, radius float32) {
	t := c.Theme()
	if bm := s.covers.get(url); bm != nil {
		ui.Image(c, bm).Absolute().Left(0).Top(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius)
		return
	}
	if url != "" {
		s.covers.request(url)
	}
	ui.Box(c).Fill().Radius(radius).Background(t.SurfaceHover)
}

// paintDeckBackdrop 画通用台历页背景（Cloudy ui_style_daily.go:258-286）。
func paintDeckBackdrop(p *ui.Painter, r ui.Rect, bm *ui.Bitmap, deep, rich, glow ui.Color,
	glows bool, cx, cy, lit, sweep float32) {
	const angle = 90
	white := ui.Hex("#ffffff")
	p.Clip(r, deckDailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: angle + 10, Oklab: true, Stops: []ui.GradientStop{
			{Color: rich, At: 0}, {Color: deep, At: 0.8},
		}}, 0)
		if bm != nil {
			p.ImageRegion(bm, ui.Rect{W: 48, H: 48}, coverRect(r), ui.ImageOptions{Tint: white.Alpha(0.24)})
		}
		p.FillGradient(r, ui.LinearGradient{Angle: angle, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0), At: 0.25}, {Color: deep.Alpha(0.8), At: 1},
		}}, 0)
		if glows {
			g := 50 + 20*lit
			p.Shadow(ui.Rect{X: cx - g, Y: cy - g, W: 2 * g, H: 2 * g}, g, 0, 0, 120+40*lit, 30,
				glow.Alpha(0.22+0.18*lit))
		}
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0,
			white.Alpha(0.1*lit))
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	p.Stroke(r, white.Alpha(0.1+0.1*lit), deckDailyRadius, 1)
}

// coverRect 是 48×48 封面纹理铺满整张卡片的源矩形（与既有卡片同一算法）。
func coverRect(r ui.Rect) ui.Rect {
	return ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
}
