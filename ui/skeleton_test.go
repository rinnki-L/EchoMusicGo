package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 骨架屏占位块确实以面板块色绘制（非空白）。
func TestSkeletonRowsRender(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Box(c).Fill().Padding(20).Children(func() {
			skeletonRows(c, c.Theme(), 2)
		})
	}, 400, 300)
	tt.Frame()
	// 容器 padding20 + 每行 padding8 => 首个占位方块左上 (28,28)，宽高 40，取中心 (48,48)。
	got := pixelAt(tt.Image(), 48, 48)
	if want := colorHex(appTheme().Surface); got != want {
		t.Fatalf("骨架屏方块颜色 = %v, want Surface %v", got, want)
	}
}

// 列表行 hover 时出现 Surface 底色（对齐卡片 hover 的观感）。
func TestTrackRowHoverChangesSurface(t *testing.T) {
	s := newTestShell(ShellDeps{})
	list := ui.ListState{}
	rows := []SearchRow{rowOfSong(song("1", "歌一"))}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Box(c).Fill().Padding(20).Children(func() {
			s.trackRows(c, c.Theme(), &list, rows, false, selectionScopeNone)
		})
	}, 400, 200)
	tt.Frame()

	// 第一行左边缘 (24,30)：避开 14 圆角，也避开从 x=28 开始的封面。
	before := pixelAt(tt.Image(), 24, 30)
	tt.Move(120, 34)
	tt.Frame()
	tt.Advance(200 * time.Millisecond) // hover 底色淡入（motionHover）走完
	tt.Frame()
	after := pixelAt(tt.Image(), 24, 30)
	if before == after {
		t.Fatalf("hover 后列表行底色未变化：%v", before)
	}
	if want := colorHex(appTheme().Surface); after != want {
		t.Fatalf("hover 行底色 = %v, want Surface %v", after, want)
	}
}
