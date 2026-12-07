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

// npFlyRects 是播放页展开时四件东西从播放栏到整页的起终点（窗口坐标）。
// 终点按歌词页左列的实际排版公式估算；内容在最后一小段淡入，微小误差由
// 交叉淡化吸收。
type npFlyRects struct {
	coverS, coverE ui.Rect
	titleS, titleE ui.Rect
	scrubS, scrubE ui.Rect
	playS, playE   ui.Rect
}

func npFlyGeometry(w, h float32) npFlyRects {
	barY := h - 92
	sideW := float32(clampF((float64(w)-60)/3.5, 120, 320))
	middleX := 14 + 16 + sideW + 10
	middleW := w - 28 - 32 - 2*sideW - 20
	start := npFlyRects{
		coverS: ui.Rect{X: 30, Y: barY + 16, W: 48, H: 48},
		titleS: ui.Rect{X: 88, Y: barY + 20, W: max(0, sideW-58), H: 18},
		scrubS: ui.Rect{X: middleX + 48, Y: barY + 52, W: max(0, middleW-96), H: 4},
		playS:  ui.Rect{X: middleX + middleW/2 - 20, Y: barY + 26, W: 40, H: 40},
	}

	bodyH := h - 96
	side := min(npSideMax(w), w*0.32)
	if side < 240 {
		side = min(240, w*0.4)
	}
	padX := max(float32(40), w*0.05)
	cover := min(side, h*0.42)
	// 封面以下：6 个 14 gap + 标题/歌手/计数/进度/控件/音量约 237。
	colTop := 96 + max(0, (bodyH-24-(cover+237))/2)
	end := npFlyRects{
		coverE: ui.Rect{X: padX, Y: colTop, W: cover, H: cover},
		titleE: ui.Rect{X: padX, Y: colTop + cover + 14, W: side, H: 30},
	}
	scrubY := end.titleE.Y + 30 + 14 + 18 + 14 + 20 + 14
	end.scrubE = ui.Rect{X: padX, Y: scrubY, W: side, H: 18}
	end.playE = ui.Rect{X: padX + (side-52)/2, Y: scrubY + 18 + 14, W: 52, H: 52}
	return npFlyRects{
		coverS: start.coverS, coverE: end.coverE,
		titleS: start.titleS, titleE: end.titleE,
		scrubS: start.scrubS, scrubE: end.scrubE,
		playS: start.playS, playE: end.playE,
	}
}

// npFlyCoverRect 返回展开进度 k 时飞行封面的窗口矩形（测试用）。
func npFlyCoverRect(w, h, k float32) ui.Rect {
	g := npFlyGeometry(w, h)
	return npLerpRect(g.coverS, g.coverE, k)
}

func npLerpRect(a, b ui.Rect, k float32) ui.Rect {
	return ui.Rect{
		X: a.X + (b.X-a.X)*k,
		Y: a.Y + (b.Y-a.Y)*k,
		W: a.W + (b.W-a.W)*k,
		H: a.H + (b.H-a.H)*k,
	}
}
