package ui

// 切页动效（Cloudy ui_expand.go:256-275 / motion_kit.go:313-322 的移植）：
// 新页按方向推入——前进 +34、后退 -24、同层 +10 从下浮入——340ms 贝塞尔；
// 旧页按反方向离场，两页在同一时间轴上交叉淡入淡出（约 220ms 完成）。
//
// 页内条目逐条上浮的 helper 也在这里；当前只接到本会话拥有文件的首页区块，
// 其它页面要改各自 page 构建函数才能接入。

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	pageSlideDuration = 340 * time.Millisecond
	entryRise         = 4
	entryDelay        = 40 * time.Millisecond
)

// pageSlideState 记录本页推入的起点、方向与条目批次。
type pageSlideState struct {
	init bool
	page page

	start time.Time
	fromX float32
	fromY float32
	// prevPage 是本次切页要退场的旧页；exitX/exitY 是它 0→1 的位移。
	prevPage page
	exitX    float32
	exitY    float32
	// fade/move 记录本次切页是否淡入淡出、是否带位移；newOp/oldOp 是
	// 最近一次构建实际用的透明度，测试据此断言中间帧。
	fade  bool
	move  bool
	newOp float32
	oldOp float32

	entries    map[string]*entryState
	entryAt    time.Time
	entryIndex int
}

type entryState struct {
	start time.Time
	delay time.Duration
	done  bool
}

var pageSlides = map[*Shell]*pageSlideState{}

func (s *Shell) pageSlide() *pageSlideState {
	st := pageSlides[s]
	if st == nil {
		st = &pageSlideState{}
		pageSlides[s] = st
	}
	return st
}

// pageLayer 给页面分层：详情页比列表/首页深一层。进入更深层从右推入，
// 回到更浅层从左推入，同层从下浮入。
func pageLayer(p page) int {
	switch p {
	case pagePlaylist, pageTracks, pageAlbum, pageArtist, pageSongInfo:
		return 1
	}
	return 0
}

// pageSlideOffset 返回新页起点的 X/Y 位移。
func pageSlideOffset(next, prev page) (float32, float32) {
	switch a, b := pageLayer(next), pageLayer(prev); {
	case a > b:
		return 34, 0
	case a < b:
		return -24, 0
	default:
		return 0, 10
	}
}

// pageExitOffset 返回旧页退场的目标位移：与新页方向相反。
func pageExitOffset(next, prev page) (float32, float32) {
	switch a, b := pageLayer(next), pageLayer(prev); {
	case a > b:
		return -24, 0
	case a < b:
		return 34, 0
	default:
		return 0, 10
	}
}

// pageSlideFrame 是本帧新旧两页的位移。
type pageSlideFrame struct {
	dx, dy       float32
	exitX, exitY float32
	newOpacity   float32
	oldOpacity   float32
	prev         page
	exiting      bool
}

// pageSlideMotion 推进切页动画，返回本帧新页/旧页位移与透明度。
// 完整档位移+淡入淡出；简洁档只淡入淡出；关闭/减少动态直接不播。
func (s *Shell) pageSlideMotion(c *ui.Context) pageSlideFrame {
	st := s.pageSlide()
	now := c.Now()
	if !st.init {
		st.init = true
		st.page = s.page
		return pageSlideFrame{newOpacity: 1}
	}
	if s.page != st.page {
		prev := st.page
		st.page = s.page
		fadeOn := motionLevel != motionOff && !c.Preferences().ReduceMotion
		moveOn := motionEnabled
		st.fade, st.move = fadeOn, moveOn
		st.prevPage = 0
		if fadeOn {
			st.start = now
			st.newOp, st.oldOp = 0, 1
			st.prevPage = prev
			if moveOn {
				st.fromX, st.fromY = pageSlideOffset(s.page, prev)
				st.exitX, st.exitY = pageExitOffset(s.page, prev)
			} else {
				st.fromX, st.fromY = 0, 0
				st.exitX, st.exitY = 0, 0
			}
		} else {
			st.start = time.Time{}
			st.newOp, st.oldOp = 1, 0
		}
		st.entries = map[string]*entryState{}
		st.entryAt = now
		st.entryIndex = 0
		// 切页也重新播卡片入场（详情页不经过 switchPage 时同样生效）。
		s.resetCardEntrance()
	}
	if !st.fade || st.start.IsZero() {
		st.newOp, st.oldOp = 1, 0
		return pageSlideFrame{newOpacity: 1}
	}
	elapsed := now.Sub(st.start)
	if elapsed < 0 {
		return pageSlideFrame{newOpacity: st.newOp, oldOpacity: st.oldOp}
	}
	if elapsed >= pageSlideDuration {
		st.start = time.Time{}
		st.prevPage = 0
		st.newOp, st.oldOp = 1, 0
		return pageSlideFrame{newOpacity: 1}
	}
	k := ui.EaseInOut(float32(elapsed) / float32(pageSlideDuration))
	// 交叉淡化在位移的 ~65%（约 220ms）完成，之后只剩位移落定。
	cross := clamp01(k / 0.65)
	st.newOp, st.oldOp = cross, 1-cross
	c.After(16 * time.Millisecond)
	return pageSlideFrame{
		dx: st.fromX * (1 - k), dy: st.fromY * (1 - k),
		exitX: st.exitX * k, exitY: st.exitY * k,
		newOpacity: st.newOp, oldOpacity: st.oldOp,
		prev: st.prevPage, exiting: st.oldOp > 0.001,
	}
}

// pageExitBuilding 表示正在为退场构建旧页；此时不播条目/卡片入场。
var pageExitBuilding bool

// entryEnter 给页内一个条目加入场：Y+4→0、透明度 0→1，第 n 条延迟 40ms。
// 只在切页后的那一批里播放；首帧启动或稳定页面直接返回原元素。
func (s *Shell) entryEnter(c *ui.Context, el ui.Element, key string) ui.Element {
	if !motionEnabled || pageExitBuilding {
		return el
	}
	st := s.pageSlide()
	if st.entryAt.IsZero() {
		return el
	}
	e := st.entries[key]
	if e == nil {
		idx := st.entryIndex
		st.entryIndex++
		e = &entryState{
			start: st.entryAt,
			delay: time.Duration(idx) * entryDelay,
		}
		st.entries[key] = e
	}
	if e.done {
		return el
	}
	now := c.Now()
	elapsed := now.Sub(e.start) - e.delay
	if elapsed >= pageSlideDuration {
		e.done = true
		return el
	}
	if elapsed < 0 {
		elapsed = 0
	}
	k := ui.EaseOut(float32(elapsed) / float32(pageSlideDuration))
	c.After(16 * time.Millisecond)
	return el.Opacity(k).Translate(0, (1-k)*entryRise)
}

// entryWrap 在切页批次里把一段构建包进一个不改变布局的 Box，再挂条目入场。
// 不在批次里时直接构建，连包装元素都不多一层。
func (s *Shell) entryWrap(c *ui.Context, key string, build func()) {
	if !motionEnabled || s.pageSlide().entryAt.IsZero() {
		build()
		return
	}
	box := ui.Box(c).FillWidth()
	box.Children(build)
	s.entryEnter(c, box, key)
}

// entryList 是 ui.List 的条目版：每行套 entryWrap，页面只需把 ui.List 换成它。
func (s *Shell) entryList(c *ui.Context, list *ui.ListState, n int, build func(i int)) ui.Element {
	return ui.List(c, list, n, func(i int) {
		s.entryWrap(c, fmt.Sprintf("row:%p:%d", list, i), func() { build(i) })
	})
}

// entryListSkip 让前 skip 行保持原样（详情页头部/工具栏/状态行），只给后面的
// 曲目行挂入场。n 仍是整个列表的行数。
func (s *Shell) entryListSkip(c *ui.Context, list *ui.ListState, n, skip int, build func(i int)) ui.Element {
	return ui.List(c, list, n, func(i int) {
		if i < skip {
			build(i)
			return
		}
		s.entryWrap(c, fmt.Sprintf("row:%p:%d", list, i), func() { build(i) })
	})
}

// entryColumn 给手动 Column 里逐项渲染的列表挂入场（每日推荐页）。
func (s *Shell) entryColumn(c *ui.Context, scope string, gap float32, n int, build func(i int)) {
	ui.Column(c).FillWidth().Gap(gap).Children(func() {
		for i := 0; i < n; i++ {
			i := i
			s.entryWrap(c, fmt.Sprintf("col:%s:%d", scope, i), func() { build(i) })
		}
	})
}
