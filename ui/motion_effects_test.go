package ui

// 批次 1 动效的帧级断言：计数数字滚动、内容卡入场淡入。
//
// 这些用例只钉住「肉眼可见的状态」：滚动文本仍是一整条可读字符串（不把
// 数字拆成十个节点），卡片入场第一帧透明、弹簧落定后可见；动效关闭时不隐藏。

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestRollCountNumericTransition(t *testing.T) {
	s := newTestShell(ShellDeps{})
	label := "12"
	tt := ui.NewTester(func(c *ui.Context) {
		s.applyTheme(c)
		ui.Box(c).Fill().Background(ui.Hex("#ffffff")).Padding(20).Children(func() {
			s.rollCount(c, label, 16, 600, ui.Hex("#000000"))
		})
	}, 240, 120)

	tt.Frame()
	if !tt.HasText("12") {
		t.Fatalf("初始计数未渲染：%q", tt.Texts())
	}
	label = "34"
	tt.Frame()
	if !tt.HasText("34") {
		t.Fatalf("新计数未渲染：%q", tt.Texts())
	}
	if tt.HasText("12") {
		t.Fatalf("旧计数不应再作为文本节点出现：%q", tt.Texts())
	}
	// 弹簧 420ms 落定后仍是新值，不能回跳。
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("34") {
		t.Fatalf("滚动落定后计数回跳：%q", tt.Texts())
	}
}

func TestRollCountStaticWhenMotionOff(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.motionLevel = motionOff
	label := "7"
	tt := ui.NewTester(func(c *ui.Context) {
		s.applyTheme(c)
		ui.Box(c).Fill().Background(ui.Hex("#ffffff")).Padding(20).Children(func() {
			s.rollCount(c, label, 16, 600, ui.Hex("#000000"))
		})
	}, 200, 100)
	tt.Frame()
	if !tt.HasText("7") {
		t.Fatalf("动效关闭时计数缺失：%q", tt.Texts())
	}
	label = "8"
	tt.Frame()
	if !tt.HasText("8") {
		t.Fatalf("动效关闭时新计数缺失：%q", tt.Texts())
	}
}

func TestContentCardEnterFadesIn(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(func(c *ui.Context) {
		s.applyTheme(c)
		ui.Box(c).Fill().Background(ui.Hex("#ffffff")).Padding(20).Children(func() {
			card := s.contentCard(c, c.Theme(), ContentCard{Title: "入场卡", Width: 100})
			s.cardEnter(c, card, "enter-card")
		})
	}, 320, 280)

	bg := colorHex(ui.Hex("#ffffff"))
	tt.Frame()
	if got := pixelAt(tt.Image(), 30, 30); got != bg {
		t.Fatalf("卡片入场第一帧应完全透明：got=%08x bg=%08x texts=%q", got, bg, tt.Texts())
	}
	// spring 300ms；留足延迟与回弹时间。
	tt.Advance(1200 * time.Millisecond)
	tt.Frame()
	if pixelAt(tt.Image(), 30, 30) == bg {
		t.Fatal("卡片落定后仍不可见")
	}
}

func TestContentCardEnterOnce(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(func(c *ui.Context) {
		s.applyTheme(c)
		ui.Box(c).Fill().Background(ui.Hex("#ffffff")).Padding(20).Children(func() {
			card := s.contentCard(c, c.Theme(), ContentCard{Title: "入场卡", Width: 100})
			s.cardEnter(c, card, "same-card")
		})
	}, 320, 280)
	bg := colorHex(ui.Hex("#ffffff"))
	tt.Frame()
	tt.Advance(1200 * time.Millisecond)
	tt.Frame()
	// 已入场：下一帧不再从透明开始。
	tt.Frame()
	if pixelAt(tt.Image(), 30, 30) == bg {
		t.Fatal("已入场卡片不应重新淡入")
	}
}
