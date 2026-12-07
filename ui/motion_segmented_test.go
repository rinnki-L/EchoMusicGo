package ui

// 批次 2：分段控件选中胶囊滑行的帧级断言。
//
// 胶囊底色在暗色主题下比轨道亮，按一行像素的亮度质心就能量出它滑到哪；
// 滑动中抬起 2DIP，落定回到轨道内。

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// segCapsuleCentroid 返回 y 行上胶囊像素的亮度质心（x）。
func segCapsuleCentroid(img *image.RGBA, y int) (float32, bool) {
	var sum, n float32
	for x := 0; x < img.Bounds().Dx(); x++ {
		c := img.RGBAAt(x, y)
		if c.R > 50 { // 暗色轨道约 33，胶囊约 72
			sum += float32(x)
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return sum / n, true
}

// segCapsuleTop 返回整幅图里胶囊最上一个像素的 y（胶囊在暗色轨道上
// 比文字高，文字都在胶囊内部）。
func segCapsuleTop(img *image.RGBA) (int, bool) {
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.RGBAAt(x, y).R > 50 {
				return y, true
			}
		}
	}
	return 0, false
}

func TestSegmentedCapsuleSlides(t *testing.T) {
	s := newTestShell(ShellDeps{})
	sel := 0
	tt := ui.NewTesterWith(func(c *ui.Context) {
		s.applyTheme(c)
		ui.Box(c).Fill().Background(ui.Hex("#141416")).Padding(20).Children(func() {
			cloudySegmentedNamed(c, "seg", &sel, "AAAA", "BBBB", "CCCC")
		})
	}, 480, 160, ui.TesterOptions{Dark: true})

	tt.Frame()
	before, ok := segCapsuleCentroid(tt.Image(), 44)
	if !ok {
		t.Fatal("初始胶囊未画出来")
	}
	if err := tt.Click("BBBB"); err != nil {
		t.Fatalf("点第二个分段失败：%v", err)
	}
	// 170ms：弹簧走了一半左右，应已离开原位、还没到目标。
	tt.Advance(170 * time.Millisecond)
	tt.Frame()
	mid, ok := segCapsuleCentroid(tt.Image(), 44)
	if !ok {
		t.Fatal("滑动中胶囊消失")
	}
	// 落定：再给足弹簧与回弹时间。
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	after, ok := segCapsuleCentroid(tt.Image(), 44)
	if !ok {
		t.Fatal("落定后胶囊消失")
	}
	if !(before < mid && mid < after) {
		t.Fatalf("胶囊没有向右滑：before=%.1f mid=%.1f after=%.1f", before, mid, after)
	}
	if after-before < 40 {
		t.Fatalf("胶囊位移太小：before=%.1f after=%.1f", before, after)
	}
	if mid-before < 8 || after-mid < 8 {
		t.Fatalf("胶囊不是滑行而是瞬跳：before=%.1f mid=%.1f after=%.1f", before, mid, after)
	}
}

func TestSegmentedCapsuleLiftsWhileSliding(t *testing.T) {
	s := newTestShell(ShellDeps{})
	sel := 0
	tt := ui.NewTesterWith(func(c *ui.Context) {
		s.applyTheme(c)
		ui.Box(c).Fill().Background(ui.Hex("#141416")).Padding(20).Children(func() {
			cloudySegmentedNamed(c, "seg", &sel, "AAAA", "BBBB", "CCCC")
		})
	}, 480, 160, ui.TesterOptions{Dark: true})

	tt.Frame()
	_, ok := segCapsuleCentroid(tt.Image(), 44)
	if !ok {
		t.Fatal("初始胶囊未画出来")
	}
	restTop, ok := segCapsuleTop(tt.Image())
	if !ok {
		t.Fatal("初始胶囊无纵向像素")
	}
	if err := tt.Click("BBBB"); err != nil {
		t.Fatalf("点第二个分段失败：%v", err)
	}
	tt.Advance(140 * time.Millisecond)
	tt.Frame()
	_, ok = segCapsuleCentroid(tt.Image(), 44)
	if !ok {
		t.Fatal("滑动中胶囊消失")
	}
	midTop, ok := segCapsuleTop(tt.Image())
	if !ok {
		t.Fatal("滑动中胶囊无纵向像素")
	}
	if midTop >= restTop {
		t.Fatalf("滑动中胶囊没有抬高：restTop=%d midTop=%d", restTop, midTop)
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	_, ok = segCapsuleCentroid(tt.Image(), 44)
	if !ok {
		t.Fatal("落定后胶囊消失")
	}
	finalTop, ok := segCapsuleTop(tt.Image())
	if !ok {
		t.Fatal("落定后胶囊无纵向像素")
	}
	if finalTop != restTop {
		t.Fatalf("落定后没有压平：restTop=%d finalTop=%d", restTop, finalTop)
	}
}
