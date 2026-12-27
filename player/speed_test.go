package player

// 倍速与保调开关的最小单元测试。倍速对「播放位置」的影响由 MyGo 内核保证
// （audio/position_test.go 的 TestPositionAtSpeed：2x 播放 200ms 设备时间
// 听到 400ms 的源），本层只验证 Player 把倍速/保调正确透传给当前 inner，
// 并在切歌（adoptInner）时不丢失。

import (
	"context"
	"math"
	"testing"
)

// innerSpeed/innerPitch 在持锁下读当前 inner 的倍速/保调，未开音源返回哨兵。
func innerSpeed(p *Player) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner == nil {
		return -1
	}
	return p.inner.Speed()
}

func innerPitch(p *Player) (bool, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner == nil {
		return false, false
	}
	return p.inner.PreservesPitch(), true
}

func openTestSource(t *testing.T, p *Player, frames int) {
	t.Helper()
	srv, _ := newRangeServer(t, wavBytes(frames))
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/song"}); err != nil {
		t.Fatalf("Open: %v", err)
	}
}

// 默认 1x；无音源时设值也要记住（等 Open 后生效）；非法值忽略，上限 16。
func TestPlayerSpeedDefaultsAndValidation(t *testing.T) {
	p := New()
	if got := p.Speed(); got != 1 {
		t.Fatalf("默认 Speed = %v，想要 1", got)
	}
	p.SetSpeed(2)
	if got := p.Speed(); got != 2 {
		t.Fatalf("无音源 SetSpeed(2) 后 Speed = %v，想要 2", got)
	}
	// 非法值：<=0 与 Inf 都不改。
	p.SetSpeed(0)
	p.SetSpeed(-3)
	p.SetSpeed(math.Inf(1))
	if got := p.Speed(); got != 2 {
		t.Fatalf("非法倍速改变了值：%v，想要 2", got)
	}
	// 上限与 MyGo 一致为 16。
	p.SetSpeed(32)
	if got := p.Speed(); got != maxPlaybackSpeed {
		t.Fatalf("超上限 Speed = %v，想要 %v", got, maxPlaybackSpeed)
	}
}

// 倍速/保调设置要透传给当前 inner，并在切歌后重新应用到新 inner。
func TestPlayerSpeedReappliedOnSongChange(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	openTestSource(t, p, 4000)
	defer p.Close()

	p.SetSpeed(1.5)
	p.SetPreservesPitch(true)
	if got := innerSpeed(p); got != 1.5 {
		t.Fatalf("inner.Speed = %v，想要 1.5", got)
	}
	if pitch, ok := innerPitch(p); !ok || !pitch {
		t.Fatalf("inner.PreservesPitch = %v ok=%v，想要 true", pitch, ok)
	}

	// 切歌：新的 inner 默认 1x/不保调，必须在 adoptInner 里重设。
	before := func() uint64 { p.mu.Lock(); defer p.mu.Unlock(); return p.innerGen }()
	openTestSource(t, p, 4000)
	after := func() uint64 { p.mu.Lock(); defer p.mu.Unlock(); return p.innerGen }()
	if after == before {
		t.Fatal("Open 新音源后 innerGen 未变化，切歌未发生")
	}
	if got := p.Speed(); got != 1.5 {
		t.Fatalf("切歌后 Speed = %v，想要 1.5", got)
	}
	if got := innerSpeed(p); got != 1.5 {
		t.Fatalf("切歌后 inner.Speed = %v，想要 1.5", got)
	}
	if pitch, ok := innerPitch(p); !ok || !pitch {
		t.Fatalf("切歌后 inner.PreservesPitch = %v ok=%v，想要 true", pitch, ok)
	}
}

// 保调开关可来回切，且跟随当前 inner。
func TestPlayerPreservesPitchToggle(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	openTestSource(t, p, 4000)
	defer p.Close()

	if p.PreservesPitch() {
		t.Fatal("默认应关闭保调")
	}
	p.SetPreservesPitch(true)
	if !p.PreservesPitch() {
		t.Fatal("SetPreservesPitch(true) 后应为真")
	}
	if pitch, ok := innerPitch(p); !ok || !pitch {
		t.Fatalf("打开后 inner.PreservesPitch = %v ok=%v", pitch, ok)
	}
	p.SetPreservesPitch(false)
	if p.PreservesPitch() {
		t.Fatal("SetPreservesPitch(false) 后应为假")
	}
	if pitch, ok := innerPitch(p); !ok || pitch {
		t.Fatalf("关闭后 inner.PreservesPitch = %v ok=%v", pitch, ok)
	}
}
