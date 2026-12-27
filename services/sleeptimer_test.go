package services

import (
	"testing"
	"time"
)

// 睡眠定时的单元测试：用假墙钟与直接调用 onDeadline 模拟到点，不依赖真实等待。

type sleepFakeClock struct{ t time.Time }

func (c *sleepFakeClock) now() time.Time          { return c.t }
func (c *sleepFakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func sleepTimerVersion(t *SleepTimer) uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.version
}

func newSleepTimerForTest(clk *sleepFakeClock, playing *bool, fired *[]SleepTimerAction) *SleepTimer {
	return NewSleepTimer(clk.now, func() bool { return *playing }, func(a SleepTimerAction) {
		*fired = append(*fired, a)
	})
}

func TestSleepTimerStartRemainingCancel(t *testing.T) {
	clk := &sleepFakeClock{t: time.Unix(1000, 0)}
	playing := false
	var fired []SleepTimerAction
	st := newSleepTimerForTest(clk, &playing, &fired)
	defer st.Cancel()

	st.Start(10*time.Minute, SleepActionPause, false)
	if !st.Active() {
		t.Fatal("Start 后应 active")
	}
	if r, ok := st.Remaining(); !ok || r != 10*time.Minute {
		t.Fatalf("Remaining = %v ok=%v，想要 10m", r, ok)
	}
	clk.advance(4 * time.Minute)
	if r, ok := st.Remaining(); !ok || r != 6*time.Minute {
		t.Fatalf("推进后 Remaining = %v ok=%v，想要 6m", r, ok)
	}
	st.Cancel()
	if st.Active() {
		t.Fatal("Cancel 后应不 active")
	}
	if _, ok := st.Remaining(); ok {
		t.Fatal("Cancel 后 Remaining 应 ok=false")
	}
}

func TestSleepTimerDeadlineFiresAction(t *testing.T) {
	clk := &sleepFakeClock{t: time.Unix(0, 0)}
	playing := false
	var fired []SleepTimerAction
	st := newSleepTimerForTest(clk, &playing, &fired)
	defer st.Cancel()

	st.Start(3*time.Minute, SleepActionQuit, false)
	st.onDeadline(sleepTimerVersion(st))
	if len(fired) != 1 || fired[0] != SleepActionQuit {
		t.Fatalf("到点动作 = %v，想要 [Quit]", fired)
	}
	if st.Active() {
		t.Fatal("到点执行后应不 active")
	}
}

// 「播完当前曲」：到点时在播放 → pending，不立即触发；曲末回调才触发。
func TestSleepTimerFinishCurrentWaitsForTrackEnd(t *testing.T) {
	clk := &sleepFakeClock{t: time.Unix(0, 0)}
	playing := true
	var fired []SleepTimerAction
	st := newSleepTimerForTest(clk, &playing, &fired)
	defer st.Cancel()

	st.Start(2*time.Minute, SleepActionPause, true)
	st.onDeadline(sleepTimerVersion(st))
	if len(fired) != 0 {
		t.Fatalf("等曲末阶段不应立即触发：%v", fired)
	}
	if !st.Pending() || !st.ShouldHaltAtTrackEnd() {
		t.Fatal("应进入 pending 并让续播在曲末停下")
	}
	if r, ok := st.Remaining(); !ok || r != 0 {
		t.Fatalf("pending 剩余应为 0 ok=true，实际 %v ok=%v", r, ok)
	}
	st.OnTrackEnded()
	if len(fired) != 1 || fired[0] != SleepActionPause {
		t.Fatalf("曲末动作 = %v，想要 [Pause]", fired)
	}
	if st.Active() {
		t.Fatal("曲末触发后应不 active")
	}
}

// 「播完当前曲」但到点时已不在播放：立即触发。
func TestSleepTimerFinishCurrentNotPlayingFiresNow(t *testing.T) {
	clk := &sleepFakeClock{t: time.Unix(0, 0)}
	playing := false
	var fired []SleepTimerAction
	st := newSleepTimerForTest(clk, &playing, &fired)
	defer st.Cancel()

	st.Start(2*time.Minute, SleepActionQuit, true)
	st.onDeadline(sleepTimerVersion(st))
	if len(fired) != 1 || fired[0] != SleepActionQuit {
		t.Fatalf("未播放时应立即触发：%v", fired)
	}
	if st.Pending() {
		t.Fatal("未播放时不应进入 pending")
	}
}

// 重启替换：旧版本的 AfterFunc 回调被忽略，只有新计时生效。
func TestSleepTimerRestartInvalidatesOldTimer(t *testing.T) {
	clk := &sleepFakeClock{t: time.Unix(0, 0)}
	playing := false
	var fired []SleepTimerAction
	st := newSleepTimerForTest(clk, &playing, &fired)
	defer st.Cancel()

	st.Start(10*time.Minute, SleepActionQuit, false)
	oldVer := sleepTimerVersion(st)
	st.Start(20*time.Minute, SleepActionPause, false)
	st.onDeadline(oldVer) // 旧版本：忽略
	if len(fired) != 0 {
		t.Fatalf("旧计时的到点回调不应触发：%v", fired)
	}
	st.onDeadline(sleepTimerVersion(st)) // 新版本：触发
	if len(fired) != 1 || fired[0] != SleepActionPause {
		t.Fatalf("新计时动作 = %v，想要 [Pause]", fired)
	}
}

// 取消后旧回调不得触发。
func TestSleepTimerCancelInvalidatesDeadline(t *testing.T) {
	clk := &sleepFakeClock{t: time.Unix(0, 0)}
	playing := false
	var fired []SleepTimerAction
	st := newSleepTimerForTest(clk, &playing, &fired)
	defer st.Cancel()

	st.Start(5*time.Minute, SleepActionQuit, false)
	ver := sleepTimerVersion(st)
	st.Cancel()
	st.onDeadline(ver)
	if len(fired) != 0 {
		t.Fatalf("取消后到点回调不应触发：%v", fired)
	}
}
