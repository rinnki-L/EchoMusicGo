package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// speedFakePlayer 满足 PlayerControl 并实现倍速/保调可选方法。
type speedFakePlayer struct {
	fakePlayer
	speed float64
	pitch bool
}

func (p *speedFakePlayer) SetSpeed(v float64)        { p.speed = v }
func (p *speedFakePlayer) Speed() float64            { return p.speed }
func (p *speedFakePlayer) SetPreservesPitch(on bool) { p.pitch = on }
func (p *speedFakePlayer) PreservesPitch() bool      { return p.pitch }

func TestSpeedUIInitAndApply(t *testing.T) {
	p := &speedFakePlayer{fakePlayer: fakePlayer{dur: 200 * time.Second}, speed: 1.5, pitch: true}
	s := newTestShell(ShellDeps{Player: p})

	// 初值从播放器读。
	if s.speedUI != 1.5 {
		t.Fatalf("speedUI 初值 = %v，想要 1.5", s.speedUI)
	}
	if !s.speedPreserves {
		t.Fatal("speedPreserves 初值应为 true")
	}

	// 越界收敛到 [0.1,5] 并落到播放器。
	s.applySpeed(9)
	if s.speedUI != speedMax || p.speed != speedMax {
		t.Fatalf("上限收敛失败：ui=%v player=%v", s.speedUI, p.speed)
	}
	s.applySpeed(0)
	if s.speedUI != speedMin || p.speed != speedMin {
		t.Fatalf("下限收敛失败：ui=%v player=%v", s.speedUI, p.speed)
	}
	s.applySpeed(1.25)
	if p.speed != 1.25 {
		t.Fatalf("正常倍速未落到播放器：%v", p.speed)
	}

	// 保调开关。
	s.applyPreservesPitch(false)
	if s.speedPreserves || p.pitch {
		t.Fatalf("保调关闭失败：ui=%v player=%v", s.speedPreserves, p.pitch)
	}
}

// 倍速区块整帧构建不 panic。
func TestSpeedMenuFrameBuilds(t *testing.T) {
	p := &speedFakePlayer{fakePlayer: fakePlayer{dur: 200 * time.Second}, speed: 1}
	s := newTestShell(ShellDeps{Player: p})
	s.playerMenuOpen = true
	view := func(c *ui.Context) {
		s.playerMenuOpen = true
		s.playerMoreMenu(c)
	}
	tt := ui.NewTester(view, 800, 700)
	tt.Frame()
	tt.Frame()
}
