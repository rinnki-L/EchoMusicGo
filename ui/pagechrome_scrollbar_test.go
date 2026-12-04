package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 整页滚动容器向右越出 PageInset 留白（滚动条贴窗口右缘），内容列再用
// 同样的右 padding 补回来：正文右缘仍停在内容区。
func TestPageScrollKeepsContentInset(t *testing.T) {
	red := ui.RGBA(255, 0, 0, 1)
	const w, h = 400, 300
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Children(func() {
			// 还原 contentArea 的左右 40 留白。
			ui.Box(c).Fill().Padding(0, PageInset, 0, PageInset).Children(func() {
				pageScroll(c, 0, func() {
					ui.Box(c).FillWidth().Height(20).Background(red)
					ui.Column(c).Height(900).Children(func() {
						for i := 0; i < 50; i++ {
							ui.Text(c, "row")
						}
					})
				})
			})
		})
	}, w, h)
	img := tt.Image()
	left, right := -1, -1
	for x := 0; x < w; x++ {
		r, g, b, _ := img.At(x, 10).RGBA()
		if r > 60000 && g < 10000 && b < 10000 {
			if left < 0 {
				left = x
			}
			right = x
		}
	}
	if left != int(PageInset) || right != w-int(PageInset)-1 {
		t.Fatalf("内容 x = %d..%d，want %d..%d", left, right, int(PageInset), w-int(PageInset)-1)
	}
}

// 区块内的滚动条要比整页滚动条更细更短，保持主次。
func TestSectionScrollbarSmallerThanPage(t *testing.T) {
	theme := appTheme()
	page := ui.ScrollbarStyle{}.Resolve(theme)
	sec := sectionScrollbarStyle.Resolve(theme)
	if sec.TrackWidth >= page.TrackWidth || sec.ThumbWidth >= page.ThumbWidth {
		t.Fatalf("区块滚动条未更小：section track/thumb = %v/%v, page = %v/%v",
			sec.TrackWidth, sec.ThumbWidth, page.TrackWidth, page.ThumbWidth)
	}
	if sec.MinLength >= page.MinLength {
		t.Fatalf("区块滚动条最短长度未更短：%v vs %v", sec.MinLength, page.MinLength)
	}
}
