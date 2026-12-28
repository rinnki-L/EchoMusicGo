package ui

// 时计皮肤的缓存、交互与空态测试。

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPendoloGeometryCache(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	l := pendoloLayoutFor(1100, 560, 2)
	g1 := s.npPendoloGeometry(l)
	g2 := s.npPendoloGeometry(l)
	if g1 != g2 {
		t.Fatal("同一布局应复用齿轮几何缓存")
	}
	if g1.main.outline == nil || g1.hairspring == nil || g1.planets[0].outline == nil {
		t.Fatal("完整档缺少齿轮路径")
	}
	l2 := l
	l2.Detail = 1
	g3 := s.npPendoloGeometry(l2)
	if g3 == g1 || g3.main.outline == nil {
		t.Fatal("细节档变化应重建几何缓存")
	}
	if g3.planets[0].outline != nil {
		t.Fatal("简化档不应生成行星轮路径")
	}
}

func TestPendoloSeek(t *testing.T) {
	s, p := npTestShell(t, ShellDeps{})
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "第一句"},
		{At: 8 * time.Second, Text: "第二句"},
	}}
	s.npPendoloSeek(1)
	if p.seeks != 1 || p.pos != 8*time.Second {
		t.Fatalf("跳句失败：seeks=%d pos=%v", p.seeks, p.pos)
	}
	s.npPendoloSeek(-1)
	s.npPendoloSeek(99)
	if p.seeks != 1 {
		t.Fatalf("越界跳句不应 seek，seeks=%d", p.seeks)
	}
}

func TestPendoloEmptyStateRender(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricDoc = nil
	s.npSkin = "pendolo"
	s.npSkinPick = npSkinIndex("pendolo")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 900, 640)
	tt.Frame()
	if img := tt.Image(); img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatal("时计空歌词帧为空")
	}
}
