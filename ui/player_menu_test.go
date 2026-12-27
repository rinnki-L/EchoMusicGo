package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// loopFakePlayer 满足 PlayerControl 并实现 A-B 循环的三个可选方法，供弹层
// 与进度条标记测试断言调用。
type loopFakePlayer struct {
	fakePlayer
	loopStart, loopEnd time.Duration
	loopOn             bool
	cleared            int
}

func (p *loopFakePlayer) SetLoopRange(start, end time.Duration) bool {
	if start < 0 || end <= start {
		return false
	}
	p.loopStart, p.loopEnd, p.loopOn = start, end, true
	return true
}
func (p *loopFakePlayer) ClearLoop() { p.loopOn = false; p.cleared++ }
func (p *loopFakePlayer) LoopRange() (time.Duration, time.Duration, bool) {
	return p.loopStart, p.loopEnd, p.loopOn
}

func TestPlayerMenuLoopAppliesAndClears(t *testing.T) {
	p := &loopFakePlayer{fakePlayer: fakePlayer{dur: 200 * time.Second, pos: 30 * time.Second}}
	s := newTestShell(ShellDeps{Player: p})
	s.player = p

	// 先设 A 再设 B：B>A 才落到播放器。
	s.loopHasA, s.loopA = true, 10*time.Second
	s.loopHasB, s.loopB = true, 40*time.Second
	s.applyLoopRange()
	if !p.loopOn || p.loopStart != 10*time.Second || p.loopEnd != 40*time.Second {
		t.Fatalf("applyLoopRange 未落到播放器：on=%v %v-%v", p.loopOn, p.loopStart, p.loopEnd)
	}

	// B<=A：拒绝并提示，不改播放器区间。
	p.loopStart, p.loopEnd = 10*time.Second, 40*time.Second
	s.loopB = 5 * time.Second
	s.applyLoopRange()
	if p.loopStart != 10*time.Second || p.loopEnd != 40*time.Second {
		t.Fatalf("B<=A 不应改动播放器区间：%v-%v", p.loopStart, p.loopEnd)
	}

	// 清除：播放器 ClearLoop 调用一次，暂存点清空。
	s.clearLoopRange()
	if p.loopOn || p.cleared != 1 {
		t.Fatalf("clearLoopRange 未清除：on=%v cleared=%d", p.loopOn, p.cleared)
	}
	if s.loopHasA || s.loopHasB {
		t.Fatal("清除后暂存 A/B 未复位")
	}
}

// 弹层与带 A-B 标记的进度条整帧构建不 panic（DrawOver 标记在真实绘制中运行）。
func TestPlayerMenuAndLoopMarkersFrameBuilds(t *testing.T) {
	p := &loopFakePlayer{fakePlayer: fakePlayer{dur: 200 * time.Second, pos: 30 * time.Second}}
	p.loopOn, p.loopStart, p.loopEnd = true, 10*time.Second, 60*time.Second
	s := newTestShell(ShellDeps{Player: p})
	s.player = p
	s.hasPlaying = true

	view := func(c *ui.Context) {
		ui.Column(c).FillWidth().Children(func() {
			s.scrubBar(c, s.player.Position(), s.player.Duration()).FillWidth()
		})
		s.playerMenuOpen = true
		s.playerMoreMenu(c)
	}
	tt := ui.NewTester(view, 800, 600)
	tt.Frame()
	tt.Frame()
}
