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
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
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
