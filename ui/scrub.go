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
	// snap 可选：把落点吸附到最近一句歌词句首（歌词吸附开关打开且已加载时）。
	snap func(time.Duration) time.Duration
	// climaxStart/climaxEnd 是当前曲目的高潮段（0 表示无）。有值时在轨道上画
	// 一段淡色标记，帮助定位高潮。
	climaxStart time.Duration
	climaxEnd   time.Duration
}

// bar 画进度滑杆并收拢拖动语义：按住拖动期间歌曲按原进度继续响，松手才
// seek 到滑块处。键盘方向键改值不经指针，仍然立即 seek。
//
// 为什么不用 Element.Dragging：MyGo 的 Slider 走 value input，不是 Draggable()，
// 它的 Dragging() 恒为 false，而拖动期间 Changed() 每帧都为真——旧代码据此
// 判断「松手」，实际上每帧都 seek，解码器被反复打断，声音就卡在拖动点、发刺。
// 这里用 HandleInput 跟踪指针按下/松开（滑杆取到 PointerDown 后，后续 Move/Up
// 无论指针在哪都会送回它）。
func (st *scrubState) bar(c *ui.Context, player PlayerControl, pos, dur time.Duration, loopStart, loopEnd time.Duration, loopOn bool) ui.Element {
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
			target := time.Duration(st.value * float64(time.Second))
			if st.snap != nil {
				target = st.snap(target)
				// 吸附后把滑块也对到句首，避免松手瞬间又跳回原始落点。
				st.value = clampF(target.Seconds(), 0, hi)
			}
			player.Seek(target)
		}
		st.seeking = false
		st.canceled = false
	}
	// A-B 循环标记：在轨道上画两条竖线与区间淡色底。用 DrawOver 叠在主题
	// 滑杆之上，不改 Slider 的绘制与交互（拖动/松手 seek 语义不变）。
	if loopOn && dur > 0 {
		a := clampF(float64(loopStart.Seconds())/hi, 0, 1)
		b := clampF(float64(loopEnd.Seconds())/hi, 0, 1)
		if b < a {
			a, b = b, a
		}
		accent := c.Theme().Accent
		bar = bar.DrawOver(func(p *ui.Painter, r ui.Rect) {
			xa := r.X + r.W*float32(a)
			xb := r.X + r.W*float32(b)
			p.Fill(ui.Rect{X: xa, Y: r.Y, W: max(xb-xa, 0), H: r.H}, accent.Alpha(0.16), 2)
			p.Fill(ui.Rect{X: xa - 1, Y: r.Y, W: 2, H: r.H}, accent, 1)
			p.Fill(ui.Rect{X: xb - 1, Y: r.Y, W: 2, H: r.H}, accent, 1)
		})
	}
	// 高潮段标记：一段柔和的强调色底 + 两端小点，叠在滑杆之上，不拦截交互。
	if st.climaxEnd > st.climaxStart && dur > 0 {
		a := clampF(st.climaxStart.Seconds()/hi, 0, 1)
		b := clampF(st.climaxEnd.Seconds()/hi, 0, 1)
		if b < a {
			a, b = b, a
		}
		accent := c.Theme().Accent
		bar = bar.DrawOver(func(p *ui.Painter, r ui.Rect) {
			xa := r.X + r.W*float32(a)
			xb := r.X + r.W*float32(b)
			p.Fill(ui.Rect{X: xa, Y: r.Y + r.H*0.3, W: max(xb-xa, 0), H: r.H * 0.4}, accent.Alpha(0.30), 2)
			p.Fill(ui.Rect{X: xa - 1.5, Y: r.Y + r.H*0.15, W: 3, H: r.H * 0.7}, accent, 1.5)
			p.Fill(ui.Rect{X: xb - 1.5, Y: r.Y + r.H*0.15, W: 3, H: r.H * 0.7}, accent, 1.5)
		})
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
	s.seek.snap = s.snapSeek
	var loopStart, loopEnd time.Duration
	var loopOn bool
	if lp, ok := s.player.(interface {
		LoopRange() (time.Duration, time.Duration, bool)
	}); ok {
		loopStart, loopEnd, loopOn = lp.LoopRange()
	}
	return s.seek.bar(c, s.player, pos, dur, loopStart, loopEnd, loopOn)
}

// scrubShown 是进度条旁该显示的时间。
func (s *Shell) scrubShown(pos time.Duration) time.Duration { return s.seek.shown(pos) }

// snapSeek 在歌词吸附开启且有歌词时，把 seek 落点对到最近一句句首。
func (s *Shell) snapSeek(target time.Duration) time.Duration {
	if !s.lyricSnap || s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		return target
	}
	return snapToLyricLine(s.lyricDoc.Lines, target)
}

// snapToLyricLine 返回距 target 最近的一行起始时间；空列表原样返回。
func snapToLyricLine(lines []LyricLine, target time.Duration) time.Duration {
	if len(lines) == 0 {
		return target
	}
	best := lines[0].At
	bestDiff := absDuration(target - best)
	for _, ln := range lines[1:] {
		if d := absDuration(target - ln.At); d < bestDiff {
			bestDiff = d
			best = ln.At
		}
	}
	return best
}

// absDuration 返回时长绝对值。
func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
