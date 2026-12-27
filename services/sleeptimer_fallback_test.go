package services

// 睡眠定时「播完当前曲」的兜底回归：到点进入 pending（等曲末）后，如果用户
// 不是让当前曲自然播完，而是暂停/停止/切歌（播放不再前进），必须靠看门狗收尾，
// 不能永久 pending 等待。

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestSleepTimerFinishCurrentFallbackWhenPaused(t *testing.T) {
	clk := &sleepFakeClock{t: time.Unix(0, 0)}
	var playing atomic.Bool
	playing.Store(true)
	firedCh := make(chan SleepTimerAction, 4)
	st := NewSleepTimer(clk.now, func() bool { return playing.Load() }, func(a SleepTimerAction) {
		firedCh <- a
	})
	defer st.Cancel()
	st.watchEvery = 10 * time.Millisecond // 加速看门狗轮询

	st.Start(2*time.Minute, SleepActionPause, true)
	st.onDeadline(sleepTimerVersion(st))
	if !st.Pending() {
		t.Fatal("到点在播放应进入 pending")
	}

	// 仍在播放时不应提前触发。
	select {
	case a := <-firedCh:
		t.Fatalf("仍在播放时不应触发动作，却收到 %v", a)
	case <-time.After(60 * time.Millisecond):
	}

	// 用户暂停当前曲（非自然结束）：播放转 false，看门狗应兜底触发。
	playing.Store(false)
	select {
	case a := <-firedCh:
		if a != SleepActionPause {
			t.Fatalf("兜底动作=%v，想要 Pause", a)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("非自然结束后看门狗未兜底触发，pending 会永久等待")
	}
	if st.Pending() || st.Active() {
		t.Fatal("兜底触发后应清空 active/pending")
	}
}
