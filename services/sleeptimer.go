package services

// 睡眠定时（定时关闭）：墙钟计时，到点执行「暂停播放」或「退出应用」。
// 可选「播完当前曲」：到点时若仍在播放，不打断当前曲，等它自然播完再执行；
// 期间接线层的自动续播会查询 ShouldHaltAtTrackEnd 从而不续播。

import (
	"sync"
	"time"
)

// SleepTimerAction 是定时到点后的动作。
type SleepTimerAction int

const (
	// SleepActionPause 暂停播放。
	SleepActionPause SleepTimerAction = iota
	// SleepActionQuit 退出应用。
	SleepActionQuit
)

// SleepTimer 是一次性的墙钟睡眠定时器。零值不可用，用 NewSleepTimer。
type SleepTimer struct {
	mu sync.Mutex
	// now 是墙钟时间源（默认 time.Now），供剩余时间计算与测试注入。
	now func() time.Time
	// playing 报告播放器当前是否在播（(约为) 到点判断「播完当前曲」用）。
	playing func() bool
	// onAction 执行到点动作。
	onAction func(SleepTimerAction)

	timer *time.Timer
	// version 每次 Start/Cancel/触发都自增，用来让旧的 AfterFunc 回调失效。
	version uint64

	deadline      time.Time
	action        SleepTimerAction
	finishCurrent bool
	active        bool
	// pending：已到点但在等当前曲播完。
	pending bool
	// watch 是 pending 阶段的兜底看门狗：周期检查播放是否已停（暂停/停止/切歌
	// 让「当前曲」不再前进），避免非自然结束时永久等待；watchEvery 为检查间隔。
	watch      *time.Timer
	watchEvery time.Duration
}

// NewSleepTimer 构造睡眠定时器。now/playing/onAction 为 nil 时分别回落到
// time.Now / 恒 false / 空操作。
func NewSleepTimer(now func() time.Time, playing func() bool, onAction func(SleepTimerAction)) *SleepTimer {
	if now == nil {
		now = time.Now
	}
	if playing == nil {
		playing = func() bool { return false }
	}
	return &SleepTimer{now: now, playing: playing, onAction: onAction, watchEvery: time.Second}
}

// Start 在 d 后触发 action。finishCurrent 为真时到点若仍在播放则等当前曲自然
// 播完再执行。已有计时会被替换；d<=0 忽略。
func (t *SleepTimer) Start(d time.Duration, action SleepTimerAction, finishCurrent bool) {
	if t == nil || d <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.version++
	ver := t.version
	if t.timer != nil {
		t.timer.Stop()
	}
	if t.watch != nil {
		t.watch.Stop()
		t.watch = nil
	}
	t.deadline = t.now().Add(d)
	t.action = action
	t.finishCurrent = finishCurrent
	t.active = true
	t.pending = false
	t.timer = time.AfterFunc(d, func() { t.onDeadline(ver) })
}

// Cancel 取消计时并清空状态。
func (t *SleepTimer) Cancel() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.version++
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	if t.watch != nil {
		t.watch.Stop()
		t.watch = nil
	}
	t.active = false
	t.pending = false
	t.deadline = time.Time{}
}

// Active 报告是否在计时（含「等当前曲播完」的 pending 阶段）。
func (t *SleepTimer) Active() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.active
}

// Pending 报告是否已到点、正在等当前曲播完。
func (t *SleepTimer) Pending() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.active && t.pending
}

// SleepTimerState 是一次性快照，供 UI/接线读取当前定时状态。
type SleepTimerState struct {
	Active        bool
	Pending       bool
	Remaining     time.Duration
	Action        SleepTimerAction
	FinishCurrent bool
}

// State 返回当前定时状态快照（一次加锁读全部字段，避免多次读取不一致）。
func (t *SleepTimer) State() SleepTimerState {
	if t == nil {
		return SleepTimerState{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	st := SleepTimerState{
		Active:        t.active,
		Pending:       t.active && t.pending,
		Action:        t.action,
		FinishCurrent: t.finishCurrent,
	}
	if t.active && !t.pending {
		if d := t.deadline.Sub(t.now()); d > 0 {
			st.Remaining = d
		}
	}
	return st
}

// Remaining 返回墙钟剩余时间与是否仍在计时。pending（等曲末）阶段剩余为 0。
func (t *SleepTimer) Remaining() (time.Duration, bool) {
	if t == nil {
		return 0, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.active {
		return 0, false
	}
	if t.pending {
		return 0, true
	}
	d := t.deadline.Sub(t.now())
	if d < 0 {
		d = 0
	}
	return d, true
}

// ShouldHaltAtTrackEnd 报告是否该在曲末停下：已到点且在等当前曲播完。接线层
// 在自动续播取源时查询它，为真则不续播，让当前曲自然收尾。
func (t *SleepTimer) ShouldHaltAtTrackEnd() bool {
	return t.Pending()
}

// OnTrackEnded 由「曲目自然播完」的接线调用：若在等当前曲播完则执行动作。
func (t *SleepTimer) OnTrackEnded() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if !t.active || !t.pending {
		t.mu.Unlock()
		return
	}
	action := t.action
	t.active = false
	t.pending = false
	t.version++
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	if t.watch != nil {
		t.watch.Stop()
		t.watch = nil
	}
	t.mu.Unlock()
	t.fire(action)
}

// onDeadline 是 AfterFunc 的回调。ver 与当前 version 不符（已被取消/替换）时忽略。
func (t *SleepTimer) onDeadline(ver uint64) {
	t.mu.Lock()
	if ver != t.version || !t.active {
		t.mu.Unlock()
		return
	}
	finish := t.finishCurrent
	t.mu.Unlock()

	if finish && t.playing() {
		// 等当前曲播完：先进入 pending，不动播放。同时启动兜底看门狗：若在等
		// 待期间用户暂停/停止/切歌使播放不再前进，看门狗会收尾，避免永久等待。
		t.mu.Lock()
		if ver == t.version && t.active {
			t.pending = true
			t.startWatchLocked(ver)
		}
		t.mu.Unlock()
		return
	}

	// 直接执行。
	t.mu.Lock()
	if ver != t.version || !t.active {
		t.mu.Unlock()
		return
	}
	action := t.action
	t.active = false
	t.pending = false
	t.version++
	t.timer = nil
	t.mu.Unlock()
	t.fire(action)
}

func (t *SleepTimer) fire(action SleepTimerAction) {
	if t.onAction != nil {
		t.onAction(action)
	}
}

// startWatchLocked 启动/重排 pending 阶段的兜底看门狗；调用方须持锁。
func (t *SleepTimer) startWatchLocked(ver uint64) {
	if t.watch != nil {
		t.watch.Stop()
	}
	every := t.watchEvery
	if every <= 0 {
		every = time.Second
	}
	t.watch = time.AfterFunc(every, func() { t.onWatch(ver) })
}

// onWatch 是 pending 兜底看门狗的周期检查：仍在播放就继续等；一旦播放已停
// （暂停/停止/切歌导致当前曲不再前进），执行到点动作，绝不永久等待。
func (t *SleepTimer) onWatch(ver uint64) {
	t.mu.Lock()
	if ver != t.version || !t.active || !t.pending {
		t.mu.Unlock()
		return
	}
	if t.playing() {
		// 仍在播放：重排下一次检查。
		t.startWatchLocked(ver)
		t.mu.Unlock()
		return
	}
	action := t.action
	t.active = false
	t.pending = false
	t.version++
	if t.watch != nil {
		t.watch.Stop()
		t.watch = nil
	}
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.mu.Unlock()
	t.fire(action)
}
