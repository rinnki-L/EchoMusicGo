package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDesktopLyricAdjustSize(t *testing.T) {
	var saved []int
	s := newTestShell(ShellDeps{
		SaveDesktopLyricSize: func(size int) error { saved = append(saved, size); return nil },
	})
	s.desktopLyricSize = 30

	s.desktopLyricAdjustSize(2)
	if s.desktopLyricSize != 32 || len(saved) != 1 || saved[0] != 32 {
		t.Fatalf("放大后 size=%d saved=%v", s.desktopLyricSize, saved)
	}
	s.desktopLyricAdjustSize(-100)
	if s.desktopLyricSize != 16 {
		t.Fatalf("下限应为 16，实际 %d", s.desktopLyricSize)
	}
	s.desktopLyricAdjustSize(1000)
	if s.desktopLyricSize != 72 {
		t.Fatalf("上限应为 72，实际 %d", s.desktopLyricSize)
	}
	// 到边界后重复调整不应再落盘。
	before := len(saved)
	s.desktopLyricAdjustSize(10)
	if len(saved) != before {
		t.Fatalf("到上限仍写盘: %v", saved)
	}
}

func TestDesktopLyricCycleSkin(t *testing.T) {
	s := newTestShell(ShellDeps{SaveLyricSkin: func(string) error { return nil }})
	if s.lyricSkin != "cover" {
		t.Fatalf("默认皮肤 %q", s.lyricSkin)
	}
	s.desktopLyricCycleSkin()
	if s.lyricSkin != "mono" {
		t.Fatalf("第一次切换应到 mono，实际 %q", s.lyricSkin)
	}
	for i := 0; i < len(lyricSkins); i++ {
		s.desktopLyricCycleSkin()
	}
	if s.lyricSkin != "mono" {
		t.Fatalf("应循环回 mono，实际 %q", s.lyricSkin)
	}
}

func TestSetDesktopLyricStyle(t *testing.T) {
	var gotNext, gotBold bool
	var gotAlign int
	s := newTestShell(ShellDeps{SaveDesktopLyricStyle: func(next, bold bool, align int) error {
		gotNext, gotBold, gotAlign = next, bold, align
		return nil
	}})
	s.setDesktopLyricStyle(false, false, 2)
	if s.desktopLyricNextLine || s.desktopLyricBold || s.desktopLyricAlign != 2 {
		t.Fatalf("应用失败: next=%v bold=%v align=%d", s.desktopLyricNextLine, s.desktopLyricBold, s.desktopLyricAlign)
	}
	if gotNext || gotBold || gotAlign != 2 {
		t.Fatalf("未落盘: %v %v %d", gotNext, gotBold, gotAlign)
	}
	s.setDesktopLyricStyle(true, true, 9)
	if s.desktopLyricAlign != 0 {
		t.Fatalf("越界对齐应收敛到 0，实际 %d", s.desktopLyricAlign)
	}
}

func TestDesktopLyricControlsVisible(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	tt := ui.NewTester(DesktopLyricsView(s), 640, 200)
	tt.Frame()
	for _, want := range []string{"A−", "A+", "配色·跟随封面", "播放", "下一行", "粗体"} {
		if !tt.HasText(want) {
			t.Fatalf("浮窗缺少调节项 %q：%v", want, tt.Texts())
		}
	}
}

func TestLyricWindowSizeAfterDrag(t *testing.T) {
	cases := []struct {
		w, h, dx, dy float32
		wantW, wantH int
	}{
		{900, 200, 100, 50, 1000, 250},
		{100, 100, 0, 0, 360, 100},
		{100, 50, 0, 0, 360, 96},
		{1500, 550, 500, 500, 1600, 600},
	}
	for _, c := range cases {
		w, h := lyricWindowSizeAfterDrag(c.w, c.h, c.dx, c.dy)
		if w != c.wantW || h != c.wantH {
			t.Fatalf("drag %+v => %dx%d, want %dx%d", c, w, h, c.wantW, c.wantH)
		}
	}
}
