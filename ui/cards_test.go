package ui

// 内容卡与背景氛围的针对性测试。
//
//   - 渐变结构：五档位置/不透明度对齐上游软件回退（ThemeBackground.qml:108-133），
//     面板合成后必须是不透明色标（MyGo 的渐变填充不叠在纯色背景上）。
//   - 内容卡：hover 时卡面换 SurfaceHover（上游 hover 的近似），封面元素存在
//     （无 URL 时是音符占位），点击整卡生效。
//   - 榜单卡：本轮从纯文字改成「封面 + 两行标题」的内容卡，这里钉住它确实画了封面。

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/api/rankcatalog"
)

// TestContentCardHoverChangesSurface：鼠标进入卡片后卡面从 Surface 变成 SurfaceHover。
func TestContentCardHoverChangesSurface(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Box(c).Fill().Padding(20).Children(func() {
			s.contentCard(c, c.Theme(), ContentCard{
				Title:    "卡片标题",
				Subtitle: "副文本",
				Width:    150,
			})
		})
	}, 400, 300)
	tt.Frame()
	if !tt.HasText("卡片标题") {
		t.Fatal("卡片标题未渲染")
	}
	// 卡片左上角 (20,20)，圆角 14；取左边缘 (24,40)：避开圆角，
	// 也避开从 (26,26) 开始的封面。
	before := pixelAt(tt.Image(), 24, 40)
	tt.Move(95, 95)
	tt.Frame()
	after := pixelAt(tt.Image(), 24, 40)
	if before == after {
		t.Fatalf("hover 后卡面颜色未变化：%v", before)
	}
	if want := colorHex(appTheme().Surface); before != want {
		t.Fatalf("静止卡面 = %v, want Surface %v", before, want)
	}
	if want := colorHex(appTheme().SurfaceHover); after != want {
		t.Fatalf("hover 卡面 = %v, want SurfaceHover %v", after, want)
	}
}

func pixelAt(img *image.RGBA, x, y int) uint32 {
	c := img.RGBAAt(x, y)
	return uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
}

func colorHex(c ui.Color) uint32 {
	return uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | 0xff
}

// TestRanksRenderCoverAndOpen：榜单卡必须画封面（无 URL 时是占位音符），
// 点卡片进榜单详情。
func TestRanksRenderCoverAndOpen(t *testing.T) {
	s := newTestShell(ShellDeps{})
	id := uint64(42)
	s.ranks = []rankcatalog.Rank{{
		ID:              &id,
		Title:           "榜单甲",
		UpdateFrequency: "每天更新",
		Description:     "榜单简介",
	}}
	s.rankState = stateLoaded
	// 阻止 View 首次进入时 reloadDiscovery 覆盖手工准备的榜单状态。
	s.discoveryStarted = true

	// 发现页区块重排后「排行榜」在最下方，窗口需够高才能点到底部卡片。
	tt := ui.NewTester(ShellView(s), 1200, 1600)
	tt.Frame()
	if !tt.HasText("榜单甲") || !tt.HasText("每天更新") {
		t.Fatal("榜单卡未渲染标题与更新频率")
	}
	if !tt.HasText("♪") {
		t.Fatal("榜单卡应显示封面占位")
	}
	if err := tt.Click("榜单甲"); err != nil {
		t.Fatalf("点击榜单卡失败: %v", err)
	}
	tt.Frame()
	if s.page != pageTracks {
		t.Fatalf("点击榜单卡应进详情页，page=%v", s.page)
	}
}
