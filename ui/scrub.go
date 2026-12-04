package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// scrubState 是一条进度滑杆的拖动状态：按住期间只改显示、不动播放位置，
// 松手后才 seek 一次。
type scrubState struct {
	value    float64
	seeking  bool // 用户改过值，还没 seek
	held     bool // 指针正按在滑杆上
	canceled bool // 按下被系统夺走，落点不算数
}

// bar 画进度滑杆并收拢拖动语义：按住拖动期间歌曲按原进度继续响，松手才
// seek 到滑块处。键盘方向键改值不经指针，仍然立即 seek。
//
// 为什么不用 Element.Dragging：MyGo 的 Slider 走 value input，不是 Draggable()，
// 它的 Dragging() 恒为 false，而拖动期间 Changed() 每帧都为真——旧代码据此
// 判断「松手」，实际上每帧都 seek，解码器被反复打断，声音就卡在拖动点、发刺。
// 这里用 HandleInput 跟踪指针按下/松开（滑杆取到 PointerDown 后，后续 Move/Up
// 无论指针在哪都会送回它）。
func (st *scrubState) bar(c *ui.Context, player PlayerControl, pos, dur time.Duration) ui.Element {
	hi := dur.Seconds()
	if hi <= 0 {
		hi = 1
	}
	if !st.seeking {
		st.value = clampF(float64(pos.Seconds()), 0, hi)
	}
	bar := ui.Slider(c, &st.value, 0, hi)
	bar.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			st.held = true
		case ui.InputPointerUp:
			st.held = false
			// 系统夺走按下（失焦、窗口关闭等）不算落点：不 seek，回到实际进度。
			st.canceled = ev.Canceled
		}
		return false
	})
	if bar.Changed() {
		st.seeking = true
	}
	if st.seeking && !st.held {
		if player != nil && dur > 0 && !st.canceled {
			player.Seek(time.Duration(st.value * float64(time.Second)))
		}
		st.seeking = false
		st.canceled = false
	}
	return bar
}

// shown 是进度条旁该显示的时间：拖动中跟手，否则跟播放。
func (st *scrubState) shown(pos time.Duration) time.Duration {
	if st.seeking {
		return time.Duration(st.value * float64(time.Second))
	}
	return pos
}

// scrubBar 是播放栏/Now Playing 共用的进度滑杆。
func (s *Shell) scrubBar(c *ui.Context, pos, dur time.Duration) ui.Element {
	return s.seek.bar(c, s.player, pos, dur)
}

// scrubShown 是进度条旁该显示的时间。
func (s *Shell) scrubShown(pos time.Duration) time.Duration { return s.seek.shown(pos) }
