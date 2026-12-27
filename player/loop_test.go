package player

// A-B 循环封装的最小单元测试：设置/清除、参数校验、切歌重置、自然播完重置。
// 循环的「无缝回跳」由 MyGo 内核保证（audio/position_test.go 的
// TestPositionWrapsLoops），本层只验证区间正确落到 inner 与被重置的时机。

import (
	"testing"
	"time"
)

func innerLoop(p *Player) (bool, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner == nil {
		return false, false
	}
	return p.inner.Loop(), true
}

// 8kHz 单声道，8000 帧 = 1 秒。
func TestPlayerSetLoopRangeAndClear(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	openTestSource(t, p, 8000) // 1s
	defer p.Close()

	if _, _, active := p.LoopRange(); active {
		t.Fatal("新建不应有 A-B 循环")
	}
	if !p.SetLoopRange(100*time.Millisecond, 500*time.Millisecond) {
		t.Fatal("合法区间 SetLoopRange 应返回 true")
	}
	s, e, active := p.LoopRange()
	if !active || s != 100*time.Millisecond || e != 500*time.Millisecond {
		t.Fatalf("LoopRange = %v-%v active=%v", s, e, active)
	}
	if on, ok := innerLoop(p); !ok || !on {
		t.Fatalf("inner.Loop = %v ok=%v，想要 true", on, ok)
	}

	// 非法区间：end<=start、负起点都不改现状。
	if p.SetLoopRange(400*time.Millisecond, 300*time.Millisecond) {
		t.Fatal("end<=start 应被拒绝")
	}
	if p.SetLoopRange(-1, 300*time.Millisecond) {
		t.Fatal("负起点应被拒绝")
	}
	if s, e, _ := p.LoopRange(); s != 100*time.Millisecond || e != 500*time.Millisecond {
		t.Fatalf("非法设置改动了区间：%v-%v", s, e)
	}

	// end<=0：循环到曲末。
	if !p.SetLoopRange(200*time.Millisecond, 0) {
		t.Fatal("end=0 且时长已知应成功（循环到曲末）")
	}
	if s, e, active := p.LoopRange(); !active || s != 200*time.Millisecond || e < 900*time.Millisecond {
		t.Fatalf("循环到曲末的区间 = %v-%v active=%v", s, e, active)
	}

	// 清除。
	p.ClearLoop()
	if _, _, active := p.LoopRange(); active {
		t.Fatal("ClearLoop 后应为非活动")
	}
	if on, ok := innerLoop(p); !ok || on {
		t.Fatalf("ClearLoop 后 inner.Loop = %v ok=%v，想要 false", on, ok)
	}
}

// 切歌自动重置：新 inner 不应带着上一首的 A-B 区间。
func TestPlayerLoopResetOnSongChange(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	openTestSource(t, p, 8000)
	defer p.Close()

	if !p.SetLoopRange(100*time.Millisecond, 400*time.Millisecond) {
		t.Fatal("SetLoopRange 失败")
	}
	openTestSource(t, p, 8000) // 切歌
	if _, _, active := p.LoopRange(); active {
		t.Fatal("切歌后 A-B 循环应被重置")
	}
	if on, ok := innerLoop(p); !ok || on {
		t.Fatalf("切歌后新 inner.Loop = %v ok=%v，想要 false", on, ok)
	}
}

// 自然播完自动重置：naturalEnd 处理器清掉区间。
func TestPlayerLoopResetOnNaturalEnd(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	openTestSource(t, p, 8000)
	defer p.Close()

	if !p.SetLoopRange(100*time.Millisecond, 400*time.Millisecond) {
		t.Fatal("SetLoopRange 失败")
	}
	p.mu.Lock()
	inner, gen := p.inner, p.innerGen
	p.mu.Unlock()
	p.naturalEnd(inner, gen)
	if _, _, active := p.LoopRange(); active {
		t.Fatal("自然播完后 A-B 循环应被重置")
	}
	// 过期回调（gen 不匹配）不得误清：重设后再用一个错的 gen 调 naturalEnd。
	if !p.SetLoopRange(100*time.Millisecond, 400*time.Millisecond) {
		t.Fatal("重设 SetLoopRange 失败")
	}
	p.naturalEnd(inner, gen+100)
	if _, _, active := p.LoopRange(); !active {
		t.Fatal("过期 gen 的 naturalEnd 不应清除当前循环")
	}
}
