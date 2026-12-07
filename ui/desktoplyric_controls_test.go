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

func TestDesktopLyricLookCyclesFiveStyles(t *testing.T) {
	var saved []string
	s := newTestShell(ShellDeps{SaveDesktopLyricLook: func(look string) error {
		saved = append(saved, look)
		return nil
	}})
	if s.desktopLyricLook != "glass" {
		t.Fatalf("默认样式应为 glass，实际 %q", s.desktopLyricLook)
	}
	for _, want := range []string{"light", "outline", "color", "plain", "glass"} {
		s.setDesktopLyricLook(want)
		if s.desktopLyricLook != want {
			t.Fatalf("样式应为 %q，实际 %q", want, s.desktopLyricLook)
		}
	}
	if len(saved) != 5 {
		t.Fatalf("应保存五次，实际 %v", saved)
	}
}

func TestLyricToolsFollowScreenMiddle(t *testing.T) {
	cases := []struct {
		name           string
		areaY, areaH   int
		winY, winH     int
		cur, wantUnder bool
	}{
		{"默认底部在上", 0, 1000, 850, 150, false, false},
		{"上半屏翻到下方", 0, 1000, 100, 150, false, true},
		{"中线附近不抖", 0, 1000, 410, 150, false, false},
		{"已在下保持", 0, 1000, 400, 150, true, true},
		{"越线后翻回", 0, 1000, 500, 150, true, false},
	}
	for _, c := range cases {
		got := lyricToolsUnder(c.areaY, c.areaH, c.winY, c.winH, c.cur)
		if got != c.wantUnder {
			t.Fatalf("%s: got under=%v want %v", c.name, got, c.wantUnder)
		}
	}
}

func TestDesktopLyricControlsVisible(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.desktopLyricMore = true
	tt := ui.NewTester(DesktopLyricsView(s), 640, 260)
	tt.Frame()
	for _, want := range []string{"A−", "A+", "跟随封面", "深色胶囊", "浅色胶囊", "白字描边", "彩色描边", "无背景", "粗体", "下一行", "播放", "更多调节"} {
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
