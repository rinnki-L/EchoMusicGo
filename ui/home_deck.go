package ui

// 首页台历 deck：逐项移植 Cloudy 1.4.2（AGPL-3.0）
// internal/app/ui_deck.go、ui_deck_pages.go 的首页翻页卡片堆叠，
// 以及 ui_daily.go 的每日推荐卡片动效。
//
// 结构与几何逐项对齐（常量见下方 deck* 与 deckDaily*）：
//   - 多页叠放：front 一整张，下面最多露 2 条 16px 的边，最底下 8px 板；
//   - 右侧书签（deckTabW 26 / tabTop 14 / tabH 34 / gap 3），点书签逐页翻过去；
//   - 页面顶部一排孔洞（y 12 / r 3 / gap 18），翻页以孔洞为轴；
//   - 拉上拉手势：前页随指针抬起，超过 2/5 或甩得够快就翻走；
//   - 翻走页 RotateX 到边缘、淡出，回到堆叠底部淡入；下页升起；
//   - 悬停底部条抬前页 0.16，首次若干次自动抬 0.26 并显示提示；
//   - 点底部条、按 Down/Up 也能翻页。
//
// 与 Cloudy 的差异（数据源/平台所限，报告里逐条记录）：
//   - 页面内容换成酷狗真实数据：每日推荐 / 为你推荐 / 官方榜单 / 私人 FM；
//     Cloudy 的 风格推荐、私人雷达、听歌周报 在酷狗 470c938 没有同义端点，
//     不造数据，不列入 deck（见 docs/architecture/11-cloudy-only.md）。
//   - Cloudy 的 backdrop() 位图模糊在 MyGo 没有等价 API，这里用同一张封面
//     位图加白色 Tint 近似，而不是模糊后的低位图。
//   - 自动提示次数记在 Shell 内存里，不落盘（Cloudy 写 settings.DeckHints）。

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/api/rankcatalog"
)

// deckPage 是台历的一页。
type deckPage int8

const (
	deckDaily deckPage = iota
	deckPick
	deckCharts
	deckFM
)

// deckAll 是台历默认的页序（也是本项目的页序，暂不支持拖动排序）。
var deckAll = []deckPage{deckDaily, deckPick, deckCharts, deckFM}

// homeDeckState 是台历的翻页状态，字段与 Cloudy ui_deck.go:37-79 一一对应。
type homeDeckState struct {
	front      deckPage
	leaving    deckPage
	flipping   bool
	arriving   deckPage
	arrives    bool
	arrived    bool
	pulling    bool
	lift       float32
	raised     float32
	gone       float32
	stripHover bool
	stripCool  bool

	pressed           bool
	pressY, pressLift float32
	pointer           func() float32
	pullAt            time.Time
	pullSpeed         float32

	flipNow, backNow bool
	let              bool

	// 自动提示：nudgeAt 是台历第一次出现的时间，到点后抬一次并显示提示。
	nudgeAt      time.Time
	nudgeAsked   bool
	nudgeStarted bool
	nudging      bool
	nudgeUntil   time.Time
	hint         bool
	hintUntil    time.Time

	target    deckPage
	targeting bool

	// bounds 是台历容器上一帧的布局矩形（测试与拖拽命中参考）。
	bounds ui.Rect
	// pullOffset 是卡片脚下拖拽把手的位移（仅在 -reach..0 内），
	// pullMax 记录本次拖拽抬到的最大幅度，松手时据此判断翻页。
	pullOffset ui.Point
	pullMax    float32

	spin deckSpinState
}

// 台历尺寸，逐字对齐 Cloudy ui_deck.go:82-98。
const (
	deckSmallMin   = 400
	deckSmallCover = 110
	deckPeek       = 16
	deckBoard      = 8
	deckHoleY      = 12
	deckHoleR      = 3
	deckHoleGap    = 18
	deckHover      = 0.16
	deckNudge      = 0.26
	deckDepth      = 3200
	deckHints      = 3
	deckTabW       = 26
	deckTabTop     = 14
	deckTabH       = 34
	deckTabGap     = 3
)

// 台历页面的尺寸，逐字对齐 Cloudy ui_daily.go:153-159。
const (
	deckDailyHeight = 212
	deckDailyRadius = 24
	deckDailyPadX   = 32
	deckStackWidth  = 300
	deckSleeveLeft  = 64
	deckSleeveSize  = 156
	deckRecordSize  = 146
)

var (
	deckSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 680 * time.Millisecond}}
	deckRiffle = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond}}
)

// deckLift 是页面抬起 p 时脚边翻起的角度（Cloudy ui_deck.go:109-112）。
func deckLift(p float32) float32 {
	p = clamp01(p)
	return float32(math.Acos(float64(1-p)) * 180 / math.Pi)
}

func deckB2F(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// deckName / deckShort / deckDesc 命名台历各页。
func deckName(pg deckPage) string {
	return [...]string{"每日推荐", "为你推荐", "官方榜单", "私人 FM"}[pg]
}

func deckShort(pg deckPage) string {
	return [...]string{"日推", "推荐", "榜单", "FM"}[pg]
}

// deckHas 报告某一页当前有没有真实内容可放。
func (s *Shell) deckHas(pg deckPage) bool {
	switch pg {
	case deckDaily:
		return len(s.daily) > 0
	case deckPick:
		return len(s.homeRows) > 0
	case deckCharts:
		return len(s.ranks) > 0
	case deckFM:
		// 私人 FM 的能力由 deps 提供，且酷狗需要登录态才有个性化推荐；
		// 两者缺一就不放这一页，免得给一张点开只有「未接入」的卡。
		return s.loggedIn && s.deps.PersonalFMNext != nil
	}
	return false
}

// deckPages 返回当前有内容的页，顺序由 deckAll 决定。
func (s *Shell) deckPages() []deckPage {
	var pages []deckPage
	for _, pg := range deckAll {
		if s.deckHas(pg) {
			pages = append(pages, pg)
		}
	}
	d := &s.deck
	if len(pages) > 0 && !slices.Contains(pages, d.front) {
		d.front = pages[0]
	}
	return pages
}

// deckOrder 返回从当前前页起的环形页序。
func (s *Shell) deckOrder(pages []deckPage) []deckPage {
	at := 0
	for i, pg := range pages {
		if pg == s.deck.front {
			at = i
		}
	}
	order := make([]deckPage, 0, len(pages))
	for i := range pages {
		order = append(order, pages[(at+i)%len(pages)])
	}
	s.deck.front = order[0]
	return order
}

// deckCover 返回某页取色的封面。
func (s *Shell) deckCover(pg deckPage) string {
	switch pg {
	case deckDaily:
		if len(s.daily) > 0 {
			return s.daily[0].Song.CoverURL
		}
	case deckPick:
		if len(s.homeRows) > 0 {
			return s.homeRows[0].Song.CoverURL
		}
	case deckCharts:
		if len(s.ranks) > 0 {
			return s.ranks[0].CoverURL
		}
	case deckFM:
		if s.fmIndex >= 0 && s.fmIndex < len(s.fmTracks) {
			return s.fmTracks[s.fmIndex].Song.CoverURL
		}
	}
	return ""
}

// deckTint 返回书签的底色：与卡片同源的封面色。
func (s *Shell) deckTint(pg deckPage) ui.Color {
	var accent ui.Color
	if url := s.deckCover(pg); url != "" {
		if c, ok := s.covers.accent(url); ok {
			accent = c
		}
	}
	_, rich, _ := dailyColors(accent)
	return rich
}

// deckInner 是台历页面可用的宽度（去掉两侧页面留白与右侧书签）。
func (s *Shell) deckInner(c *ui.Context) float32 {
	w, _ := c.Size()
	return w - s.sidebarWidthNow() - 2*PageInset - deckTabW
}

// deckNext 把前页翻走，从它被拉到的地方接着翻。
func (s *Shell) deckNext(c *ui.Context, order []deckPage) {
	d := &s.deck
	if len(order) < 2 || d.flipping {
		return
	}
	d.leaving, d.flipping = order[0], true
	d.stripCool = true
	d.front, d.lift, d.pulling = order[1], 0, false
	s.deckLearned()
	c.AnimationFrame()
}

// deckBack 把最底下那页翻到前面（Up 键）。
func (s *Shell) deckBack(c *ui.Context, order []deckPage) {
	d := &s.deck
	if len(order) < 2 || d.flipping {
		return
	}
	d.front, d.lift, d.pulling = order[len(order)-1], 0, false
	s.deckLearned()
	c.AnimationFrame()
}

// deckLearned 表示用户已经学会翻页，不再自动提示。
func (s *Shell) deckLearned() {
	s.deck.hint = false
	if s.deckHints < deckHints {
		s.deckHints = deckHints
	}
}

// deckGrip 让前页卡片可以被往上拉：过了 2/5，或甩得够快，就翻页；
// Down 键翻页，Up 键把最后一页翻回来（Cloudy ui_deck.go:201-244）。
func (s *Shell) deckGrip(g ui.Element, pg deckPage) {
	d := &s.deck
	if pg != d.front || (d.flipping && d.leaving == pg) {
		return
	}
	reach := float32(deckDailyHeight - deckHoleY)
	if _, _, ok := g.Dragged(); ok && d.pointer != nil {
		y, now := d.pointer(), time.Now()
		if !d.pressed {
			d.pressed, d.pressY, d.pressLift = true, y, d.raised
		}
		moved := d.pressY - y
		if d.pulling || moved > 4 {
			l := clamp01(d.pressLift + moved/reach)
			if dt := float32(now.Sub(d.pullAt).Seconds()); d.pulling && dt > 0 && dt < 0.2 {
				d.pullSpeed = d.pullSpeed*0.4 + (l-d.lift)/dt*0.6
			}
			d.pulling, d.lift, d.pullAt = true, l, now
		}
	} else if d.pressed {
		if _, _, ended := g.DragEnded(); !ended {
			d.pressed, d.pulling, d.pullSpeed = false, false, 0
		}
	}
	if _, _, ok := g.DragEnded(); ok {
		if d.pulling {
			d.let = true
			if d.lift > 0.4 || (d.pullSpeed > 1.5 && d.lift > 0.04) {
				d.flipNow = true
			}
		}
		d.pressed, d.pulling, d.pullSpeed = false, false, 0
	}
	if g.Shortcut(0, ui.KeyDown) {
		d.flipNow = true
	}
	if g.Shortcut(0, ui.KeyUp) {
		d.backNow = true
	}
}

// deckFlat 报告页面是否平放（只有平放时卡片才投影）。
func (s *Shell) deckFlat(pg deckPage) bool {
	d := &s.deck
	if d.flipping && d.leaving == pg {
		return false
	}
	return pg != d.front || d.raised < 0.01
}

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
