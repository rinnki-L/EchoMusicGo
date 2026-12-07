package ui

// 卡片逐张淡入（Cloudy motion_kit.go:457-476 的移植）：首页卡片第一次
// 出现时从 Y+6 浮入并淡入，第 n 张延迟 min(n,12)×18ms，spring 300ms。
//
// 不依赖 ElementTransition 的 Enter：切页时页面子树整体重建，Enter 常常
// 不触发。这里按卡片身份记开始时间，用 SpringOptions.Progress 逐帧算值，
// 同一帧重复构建也不会把动画重置（只按时间推进）。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	cardEnterRise       float32 = 6
	cardEnterStagger            = 18 * time.Millisecond
	cardEnterMaxStagger         = 12
)

var (
	cardEnterSpring = ui.SpringOptions{Duration: 300 * time.Millisecond}
	cardEnterSettle = cardEnterSpring.SettleTime()
)

// cardEnterState 是一张卡的入场起点与错峰延迟。
type cardEnterState struct {
	start time.Time
	delay time.Duration
	done  bool
}

// cardMotionState 是一次页面构建内的卡片序号与已入场卡片。
type cardMotionState struct {
	at    time.Time
	index int
	cards map[string]*cardEnterState
}

// cardMotions 按 Shell 分开：同一个测试进程会建很多 Shell，不能共用。
var cardMotions = map[*Shell]*cardMotionState{}

func (s *Shell) cardMotion() *cardMotionState {
	st := cardMotions[s]
	if st == nil {
		st = &cardMotionState{cards: map[string]*cardEnterState{}}
		cardMotions[s] = st
	}
	return st
}

// nextCardIndex 返回本帧第几张卡片；同一时刻的重复构建继续累加，
// 只影响尚未建过状态的卡片序号。
func (s *Shell) nextCardIndex(c *ui.Context) int {
	st := s.cardMotion()
	now := c.Now()
	if !now.Equal(st.at) {
		st.at = now
		st.index = 0
	}
	idx := st.index
	st.index++
	return idx
}

// resetCardEntrance 让下一次构建重新播放卡片入场（切页时调用）。
func (s *Shell) resetCardEntrance() {
	st := s.cardMotion()
	st.at = time.Time{}
	st.index = 0
	st.cards = map[string]*cardEnterState{}
}

// motionViewActive 表示正在由 Shell.View 构建真实页面。单独的 contentCard
// 单元测试（直接建卡、不跑 View）不播放入场，避免第一帧透明干扰像素断言。
var motionViewActive bool

// cardEnter 给一张卡片加入场动画，返回处理后的元素。key 是卡片的稳定
// 身份（标题 + 封面等），用于只播放一次；切页时由 resetCardEntrance 清空。
func (s *Shell) cardEnter(c *ui.Context, col ui.Element, key string) ui.Element {
	if !motionEnabled {
		return col
	}
	now := c.Now()
	st := s.cardMotion()
	e := st.cards[key]
	if e == nil {
		idx := s.nextCardIndex(c)
		e = &cardEnterState{
			start: now,
			delay: time.Duration(min(idx, cardEnterMaxStagger)) * cardEnterStagger,
		}
		st.cards[key] = e
	}
	if e.done {
		return col
	}
	elapsed := now.Sub(e.start) - e.delay
	if elapsed >= cardEnterSettle {
		e.done = true
		return col
	}
	if elapsed < 0 {
		elapsed = 0
	}
	k := min(max(float32(cardEnterSpring.Progress(elapsed)), 0), 1)
	c.After(16 * time.Millisecond)
	return col.Opacity(k).Translate(0, (1-k)*cardEnterRise)
}
