package ui

// 骨架屏：列表加载中用占位条代替空白，给出「正在加载」的视觉反馈、减少布局跳动
// （对照上游 Controls/EchoPageSkeleton / SearchResultsSkeleton 的占位思路）。
// 纯静态（不逐帧动画），避免无谓重绘；加载中的文字提示仍由调用方给出。

import "github.com/egoist/mygo/ui"

// skeletonRows 画 n 个列表占位行：左侧方块（封面位）+ 两条文字条。
func skeletonRows(c *ui.Context, t *ui.Theme, n int) {
	if n <= 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		for i := 0; i < n; i++ {
			ui.Row(c).FillWidth().Gap(10).Padding(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(40).Height(40).Radius(MediaRadius).Background(t.Surface)
				ui.Column(c).Grow(1).Gap(8).Children(func() {
					ui.Box(c).Width(180).Height(10).Radius(4).Background(t.Surface)
					ui.Box(c).Width(110).Height(8).Radius(4).Background(t.Surface)
				})
			})
		}
	})
}
