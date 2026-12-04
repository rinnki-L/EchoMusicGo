package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 歌词可以手动滚：用户滚动后自动跟随要让开一段时间，不能每帧把歌词抢回当前行。
func TestLyricsScrollStaysWhereUserPutIt(t *testing.T) {
	p := &fakePlayer{playing: true, pos: 0, dur: 5 * time.Minute}
	s := newTestShell(ShellDeps{Player: p})
	s.player = p
	s.nowPlaying = song("1", "测试曲")
	s.hasPlaying = true
	s.lyricDoc = &LyricDoc{}
	for i := 0; i < 40; i++ {
		s.lyricDoc.Lines = append(s.lyricDoc.Lines, LyricLine{
			At:   time.Duration(i) * 3 * time.Second,
			Text: fmt.Sprintf("第 %d 行歌词", i),
		})
	}
	white := ui.RGBA(255, 255, 255, 1)
	accent := ui.Hex("#ff5b6e")
	view := func(c *ui.Context) {
		ui.Column(c).FillWidth().FillHeight().Children(func() {
			s.npLyricColumn(c, s.player.Position(), accent, 600, white)
		})
	}
	tt := ui.NewTester(view, 600, 600)
	// 开局跟随在第 0 行，Y 在最上面。
	if got := s.npLyricScroll.Y; got > 0.5 {
		t.Fatalf("初始 Y = %.1f, want ≈0", got)
	}
	// 用户往下滚。
	tt.Scroll(300, 300, 0, 500)
	tt.Frame()
	userY := s.npLyricScroll.Y
	if userY <= 50 {
		t.Fatalf("滚轮没有生效：Y = %.1f", userY)
	}
	// 之后几帧不许被拉回当前行（当前行还在第 0 行，跟随目标是最上面）。
	for i := 0; i < 5; i++ {
		tt.Frame()
		if got := s.npLyricScroll.Y; npAbs32(got-userY) > 2 {
			t.Fatalf("第 %d 帧被抢回：Y %.1f → %.1f", i, userY, got)
		}
	}
	// 停手超过保持时长后，跟随恢复，逐步回到当前行。
	tt.Advance(npLyricFollowHold + 500*time.Millisecond)
	tt.Frame()
	for i := 0; i < 120 && s.npLyricScroll.Y > 2; i++ {
		tt.Frame()
		tt.Advance(20 * time.Millisecond)
	}
	if got := s.npLyricScroll.Y; got > 10 {
		t.Fatalf("超时后没有恢复跟随：Y = %.1f", got)
	}
}
