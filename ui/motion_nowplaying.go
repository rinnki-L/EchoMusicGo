package ui

// 播放页从底栏长成整窗：播放栏胶囊矩形（14 边距、80 高、40 圆角）在
// 580ms 内长到整个窗口，关闭 500ms 收回；同时把主界面压暗到 0.4。
// 出处 Cloudy ui_nowplaying.go:33-34,81-135。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	npMorphOpen  = 580 * time.Millisecond
	npMorphClose = 500 * time.Millisecond
)

// npMorphState 是当前 petal 进度：0=播放栏胶囊，1=整窗。
type npMorphState struct {
	k      float32
	open   bool
	anim   bool
	from   float32
	to     float32
	start  time.Time
	dur    time.Duration
	inited bool
}

var npMorphStates = map[*Shell]*npMorphState{}

// npMorphInit 在每帧 View 开头调用一次：首帧就打开播放页（测试/恢复）时
// 直接落在整窗，只有之后用户真正切换才播动画。
func (s *Shell) npMorphInit() {
	if _, ok := npMorphStates[s]; ok {
		return
	}
	st := &npMorphState{inited: true}
	if s.npOpen && !s.npClosing {
		st.k, st.open = 1, true
	}
	npMorphStates[s] = st
}

// npMorphProgress 推进开/关进度并返回 0..1。
func (s *Shell) npMorphProgress(c *ui.Context, open bool) float32 {
	st := npMorphStates[s]
	if st == nil {
		st = &npMorphState{inited: true}
		if open {
			st.k, st.open = 1, true
		}
		npMorphStates[s] = st
	}
	if !motionEnabled {
		if open {
			st.k = 1
		} else {
			st.k = 0
		}
		st.open, st.anim = open, false
		return st.k
	}
	if open != st.open {
		st.open = open
		st.from = st.k
		if open {
			st.to, st.dur = 1, npMorphOpen
		} else {
			st.to, st.dur = 0, npMorphClose
		}
		st.start = c.Now()
		st.anim = true
	}
	if !st.anim {
		return st.k
	}
	elapsed := c.Now().Sub(st.start)
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed >= st.dur {
		st.k = st.to
		st.anim = false
		return st.k
	}
	t := float32(elapsed) / float32(st.dur)
	st.k = st.from + (st.to-st.from)*ui.EaseInOut(t)
	c.After(16 * time.Millisecond)
	return st.k
}

// npMorphGeometry 把 0..1 插值成实际窗口矩形：从播放栏胶囊（14 边距、
// 底部 12、80 高、40 圆角）到整个窗口（0 圆角）。
func npMorphGeometry(w, h, k float32) (x, y, ww, hh, radius float32) {
	const barX, barW = float32(14), float32(14)
	const barH = float32(80)
	barY := h - 12 - barH
	barWNow := w - 2*barW
	x = barX * (1 - k)
	y = barY * (1 - k)
	ww = barWNow + (w-barWNow)*k
	hh = barH + (h-barH)*k
	radius = 40 * (1 - k)
	return
}