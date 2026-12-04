package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 进度条只应在松手时 seek 一次：按住拖动期间歌曲照原进度继续播。
//
// 旧实现用 Element.Dragging() 判断松手，但 MyGo 的 Slider 走 value input，
// Dragging() 恒为 false、Changed() 拖动时每帧都真，于是每帧 seek 一次，
// 解码器被反复打断，声音卡在拖动点并发出杂音。
func TestScrubSeeksOnlyWhenReleased(t *testing.T) {
	p := &fakePlayer{playing: true, pos: 10 * time.Second, dur: 200 * time.Second}
	s := newTestShell(ShellDeps{Player: p})
	s.player = p
	view := func(c *ui.Context) {
		ui.Column(c).FillWidth().Children(func() {
			s.scrubBar(c, s.player.Position(), s.player.Duration()).FillWidth()
		})
	}
	tt := ui.NewTester(view, 400, 60)

	// 按下并拖动 25% → 60%：过程中一次都不该 seek。
	tt.Press(100, 8)
	if p.seeks != 0 {
		t.Fatalf("按下就 seek 了 %d 次", p.seeks)
	}
	tt.Move(180, 8)
	tt.Move(240, 8)
	if p.seeks != 0 {
		t.Fatalf("拖动中 seek 了 %d 次，应当等松手", p.seeks)
	}
	// 松手：只 seek 一次，落到 60% 附近（240/400 处）。
	tt.Release(240, 8)
	if p.seeks != 1 {
		t.Fatalf("松手后 seek %d 次，want 1", p.seeks)
	}
	if got, want := p.pos.Seconds(), 120.0; math.Abs(got-want) > 4 {
		t.Fatalf("seek 到 %.1fs，want ≈%.0fs", got, want)
	}

	// 直接点击：同样只在松手时 seek 一次。
	p.seeks, p.pos = 0, 10*time.Second
	tt.ClickAt(100, 8)
	if p.seeks != 1 {
		t.Fatalf("点击 seek %d 次，want 1", p.seeks)
	}

	// 系统夺走按下（取消）：不 seek，回到实际进度。
	p.seeks = 0
	tt.Press(240, 8)
	tt.CancelPress()
	tt.Frame()
	if p.seeks != 0 {
		t.Fatalf("取消后 seek 了 %d 次，want 0", p.seeks)
	}
	if s.seek.seeking {
		t.Fatal("取消后仍处于拖动态")
	}
	if s.seek.value != s.player.Position().Seconds() {
		t.Fatalf("取消后滑块没回到实际进度：%v", s.seek.value)
	}
}
