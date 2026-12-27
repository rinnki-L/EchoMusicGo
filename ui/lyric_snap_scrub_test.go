package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 拖动进度条松手时，吸附开则 seek 到最近一句句首；关闭则落在原始位置。
func TestScrubSnapsToLyricLine(t *testing.T) {
	p := &fakePlayer{playing: true, dur: 200 * time.Second}
	s := newTestShell(ShellDeps{Player: p})
	s.player = p
	s.lyricSnap = true
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0}, {At: 100 * time.Second}, {At: 200 * time.Second},
	}}
	view := func(c *ui.Context) {
		ui.Column(c).FillWidth().Children(func() {
			s.scrubBar(c, s.player.Position(), s.player.Duration()).FillWidth()
		})
	}
	tt := ui.NewTester(view, 400, 60)

	// 点 60%（约 120s）→ 最近句首 100s。
	tt.ClickAt(240, 8)
	if p.seeks != 1 {
		t.Fatalf("seek %d 次，want 1", p.seeks)
	}
	if p.pos != 100*time.Second {
		t.Fatalf("吸附 seek=%v，期望 100s", p.pos)
	}

	// 关闭吸附后落在原始位置附近（60% ≈ 120s）。
	s.lyricSnap = false
	p.seeks, p.pos = 0, 0
	tt.ClickAt(240, 8)
	if p.seeks != 1 {
		t.Fatalf("关闭吸附 seek %d 次，want 1", p.seeks)
	}
	if got, want := p.pos.Seconds(), 120.0; math.Abs(got-want) > 6 {
		t.Fatalf("关闭吸附 seek 到 %.1fs，want ≈%.0fs", got, want)
	}
}
