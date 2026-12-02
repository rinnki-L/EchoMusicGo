package ui

// 页面骨架：所有内容页共用同一套标题区与滚动容器。
//
// 对齐上游 EchoMusicNext 的页面形态（HomePage.qml:117-148、
// EchoPageScrollContainer.qml）：
//   - 标题 30/700（Cloudy 的页标题）；
//   - 副标题 12 secondary（Theme.font(12) + Theme.secondaryText）；
//   - 标题与副标题间距 5；
//   - 页面左右留白 40 由 contentArea 的 PageInset 统一给出，
//     标题区不再各页自己 Padding；
//   - 正文滚动用 ui.Scroll，内部一列（Go 版没有 sticky header，标题区固定
//     在列表上方，等价于上游的 flow 头部）。
//
// 详情页（专辑/歌手/歌单/曲目）头部还有返回按钮与封面，共用 pageHeading
// 画标题两行，外层行由各页自己排（封面尺寸、返回位置确实是页级差异）。

import "github.com/egoist/mygo/ui"

const (
	// pageGap 是页面头部与正文、正文区块之间的统一纵向间距。
	pageGap float32 = 12
	// pageHeadingGap 对齐上游标题与副标题的 5px。
	pageHeadingGap float32 = 5
	// pageTitleWeight 是标题字重：上游 semibold，MyGo 用 600。
	pageTitleWeight = 700
)

// pageHeading 在当前父容器里画标题两行（标题 30/700 / 副标题 12
// secondary）。副标题为空时只画标题，不占空行。
func pageHeading(c *ui.Context, title, subtitle string) {
	t := c.Theme()
	ui.Text(c, title).FontSize(TitleSize).FontWeight(pageTitleWeight).MaxLines(1)
	if subtitle != "" {
		ui.Text(c, subtitle).TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1)
	}
}

// pageHeader 是列表/内容页的统一标题区：左侧标题 + 副标题，右侧可追加
// 图标动作（刷新/新建等）。动作是闭包，直接在标题行里画一个 iconButton。
func pageHeader(c *ui.Context, title, subtitle string, actions ...func()) ui.Element {
	return ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Gap(pageHeadingGap).Grow(1).Children(func() {
			pageHeading(c, title, subtitle)
		})
		for _, action := range actions {
			action()
		}
	})
}

// pageScroll 是内容页统一的滚动容器：占满剩余高度，内部是一列；
// gap 是正文区块之间的间距，由各页按上游区块密度选择。
func pageScroll(c *ui.Context, gap float32, body func()) ui.Element {
	return ui.Box(c).Fill().Grow(1).Clip().Children(func() {
		ui.Scroll(c).Absolute().Left(0).Top(0).Fill().Children(func() {
			ui.Column(c).FillWidth().Gap(gap).Children(body)
		})
		// Cloudy 的底部滚动边缘：内容滚到浮动播放栏上方时渐隐。
		scrollEdge(c, c.Theme().Background, true)
	})
}
