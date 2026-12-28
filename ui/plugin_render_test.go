package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func pluginRenderPageFixture() PluginRenderPage {
	return PluginRenderPage{
		PluginID:   "a.b",
		PluginName: "示例插件",
		ID:         "dashboard",
		Title:      "示例面板",
		Subtitle:   "声明式渲染",
		Root: PluginRenderNode{
			Type: "stack", Gap: 8, Padding: 12,
			Children: []PluginRenderNode{
				{Type: "text", Text: "来自插件的标题", FontSize: 16, FontWeight: "semibold", Wrap: true},
				{Type: "rect", Width: 120, Height: 2, Color: "border"},
				{Type: "row", Gap: 8, Children: []PluginRenderNode{
					{Type: "button", Label: "运行动作", Action: "run", Variant: "primary"},
				}},
			},
		},
		Actions: []PluginAction{{ID: "run", Label: "运行", Kind: "command"}},
	}
}

func pluginRenderDeps(pages []PluginRenderPage) PluginDeps {
	return PluginDeps{
		RenderPages: func() []PluginRenderPage { return pages },
	}
}

func TestPluginRenderPageInNavigationAndContent(t *testing.T) {
	s := newTestShell(ShellDeps{Plugin: pluginRenderDeps([]PluginRenderPage{pluginRenderPageFixture()})})
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("示例面板") {
		t.Fatalf("活动插件的渲染页应出现在侧栏导航：%q", tt.Texts())
	}
	if err := tt.Click("示例面板"); err != nil {
		t.Fatalf("点击侧栏插件页失败：%v", err)
	}
	tt.Frame()
	if s.page != pagePluginView {
		t.Fatalf("应切到插件渲染页，实际 %v", s.page)
	}
	if !tt.HasText("来自插件的标题") || !tt.HasText("来自插件：示例插件") {
		t.Fatalf("渲染页内容缺失：%q", tt.Texts())
	}
	if !tt.HasText("运行动作") {
		t.Fatalf("按钮未渲染：%q", tt.Texts())
	}
}

func TestPluginRenderPageEntryInManagement(t *testing.T) {
	page := pluginRenderPageFixture()
	row := pluginRowOf("a.b", "示例插件", true)
	row.Active = true
	row.RenderPages = []PluginRenderPage{page}
	s := newTestShell(ShellDeps{Plugin: PluginDeps{
		List:        func() ([]PluginRow, error) { return []PluginRow{row}, nil },
		RenderPages: func() []PluginRenderPage { return []PluginRenderPage{page} },
	}})
	s.navigate(pagePlugins)
	s.pluginExpanded = "a.b"
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("打开页面：示例面板") {
		t.Fatalf("插件卡片缺少渲染页入口：%q", tt.Texts())
	}
	if err := tt.Click("打开页面：示例面板"); err != nil {
		t.Fatalf("点击插件卡片渲染页入口失败：%v", err)
	}
	tt.Frame()
	if s.page != pagePluginView {
		t.Fatalf("应从插件卡片进入渲染页，实际 %v", s.page)
	}
}

func TestPluginRenderLayoutPrimitives(t *testing.T) {
	page := PluginRenderPage{
		PluginID: "a.b", PluginName: "示例", ID: "layout", Title: "布局",
		Root: PluginRenderNode{Type: "stack", Padding: 20, Gap: 12, Children: []PluginRenderNode{
			{Type: "text", Text: "第一行"},
			{Type: "row", Gap: 8, Children: []PluginRenderNode{
				{Type: "text", Text: "左块"},
				{Type: "text", Text: "右块"},
			}},
			{Type: "text", Text: "第三行"},
		}},
	}
	s := newTestShell(ShellDeps{Plugin: pluginRenderDeps([]PluginRenderPage{page})})
	s.ensurePluginContribs()
	s.openPluginRenderPage(s.pluginRenderPages[0])
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	first, ok1 := tt.Find("第一行")
	left, ok2 := tt.Find("左块")
	right, ok3 := tt.Find("右块")
	third, ok4 := tt.Find("第三行")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("布局文本未全部渲染：%q", tt.Texts())
	}
	if right.X <= left.X || left.X <= 0 {
		t.Fatalf("Row 未把子项横向排列：left=%+v right=%+v", left, right)
	}
	if absFloat32(left.Y-right.Y) > 2 {
		t.Fatalf("Row 子项未垂直对齐：left=%+v right=%+v", left, right)
	}
	if third.Y <= first.Y || left.Y <= first.Y {
		t.Fatalf("Stack 未把子项纵向排列：first=%+v left=%+v third=%+v", first, left, third)
	}
}

func absFloat32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestPluginRenderButtonRunsAction(t *testing.T) {
	up := newUpdates()
	var got []string
	s := newTestShell(ShellDeps{
		Update: up.send,
		Plugin: PluginDeps{
			RenderPages: func() []PluginRenderPage { return []PluginRenderPage{pluginRenderPageFixture()} },
			RunAction: func(_ context.Context, id, actionID string) (string, error) {
				got = append(got, id+"/"+actionID)
				return "ok", nil
			},
		},
	})
	s.ensurePluginContribs()
	s.openPluginRenderPage(s.pluginRenderPages[0])
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("运行动作"); err != nil {
		t.Fatalf("点击插件按钮失败：%v", err)
	}
	up.flush(t, 1)
	if len(got) != 1 || got[0] != "a.b/run" {
		t.Fatalf("动作未按插件/动作 id 触发：%v", got)
	}
}

func TestPluginRenderBuiltinButtonNavigates(t *testing.T) {
	page := pluginRenderPageFixture()
	page.Root = PluginRenderNode{Type: "stack", Children: []PluginRenderNode{
		{Type: "button", Label: "打开插件管理", Action: "open_plugins"},
	}}
	s := newTestShell(ShellDeps{Plugin: pluginRenderDeps([]PluginRenderPage{page})})
	s.ensurePluginContribs()
	s.openPluginRenderPage(s.pluginRenderPages[0])
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("打开插件管理"); err != nil {
		t.Fatalf("点击内置动作按钮失败：%v", err)
	}
	if s.page != pagePlugins {
		t.Fatalf("内置动作 open_plugins 应切到插件管理页，实际 %v", s.page)
	}
}

func TestPluginRenderImageControlled(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "logo.png")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	page := pluginRenderPageFixture()
	page.Root = PluginRenderNode{Type: "stack", Children: []PluginRenderNode{
		{Type: "image", Src: "images/logo.png", Width: 64, Height: 64, Fit: "contain"},
	}}
	s := newTestShell(ShellDeps{Plugin: PluginDeps{
		RenderPages: func() []PluginRenderPage { return []PluginRenderPage{page} },
		ResolveAsset: func(pluginID, src string) (string, error) {
			if pluginID != "a.b" || src != "images/logo.png" {
				return "", errors.New("unexpected")
			}
			return path, nil
		},
	}})
	s.ensurePluginContribs()
	s.openPluginRenderPage(s.pluginRenderPages[0])
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if tt.HasText("图片不可用") {
		t.Fatalf("受控图片应正常渲染：%q", tt.Texts())
	}

	// 解析失败时显示占位而不是崩溃。
	bad := pluginRenderPageFixture()
	bad.Root = PluginRenderNode{Type: "stack", Children: []PluginRenderNode{
		{Type: "image", Src: "../x.png", Width: 64, Height: 64},
	}}
	s2 := newTestShell(ShellDeps{Plugin: PluginDeps{
		RenderPages:  func() []PluginRenderPage { return []PluginRenderPage{bad} },
		ResolveAsset: func(pluginID, src string) (string, error) { return "", errors.New("越界") },
	}})
	s2.ensurePluginContribs()
	s2.openPluginRenderPage(s2.pluginRenderPages[0])
	tt2 := ui.NewTester(ShellView(s2), 1100, 720)
	tt2.Frame()
	if !tt2.HasText("图片不可用") {
		t.Fatalf("图片解析失败应显示占位：%q", tt2.Texts())
	}
}

func TestPluginRenderRectWidthRadiusBorder(t *testing.T) {
	page := PluginRenderPage{
		PluginID: "a.b", PluginName: "示例", ID: "style", Title: "样式",
		Root: PluginRenderNode{Type: "stack", Padding: 24, Children: []PluginRenderNode{
			{Type: "rect", Width: 100, Height: 40, Color: "#2ACC44",
				Radius: 16, BorderWidth: 4, BorderColor: "#FE0102"},
		}},
	}
	s := newTestShell(ShellDeps{Plugin: pluginRenderDeps([]PluginRenderPage{page})})
	s.ensurePluginContribs()
	s.openPluginRenderPage(s.pluginRenderPages[0])
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	img := tt.Image()

	green := color.RGBA{R: 0x2A, G: 0xCC, B: 0x44, A: 0xFF}
	red := color.RGBA{R: 0xFE, G: 0x01, B: 0x02, A: 0xFF}
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	greenCount, redCount := 0, 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			got := img.RGBAAt(x, y)
			if got == green {
				greenCount++
			} else if got == red {
				redCount++
			} else {
				continue
			}
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if greenCount == 0 || redCount == 0 {
		t.Fatalf("宽度/边框未渲染：green=%d red=%d", greenCount, redCount)
	}
	if width := maxX - minX + 1; width < 98 || width > 102 {
		t.Fatalf("rect 渲染宽度=%d，期望约 100（bounds %d..%d）", width, minX, maxX)
	}
	if height := maxY - minY + 1; height < 38 || height > 42 {
		t.Fatalf("rect 渲染高度=%d，期望约 40", height)
	}
	// 圆角：外接框左上角不应被填充/描边；上边中点仍应有边框色。
	if got := img.RGBAAt(minX, minY); got == green || got == red {
		t.Fatalf("左上角仍被绘制，圆角未生效: %v", got)
	}
	if got := img.RGBAAt((minX+maxX)/2, minY); got != red {
		t.Fatalf("上边框中点=%v，边框未生效", got)
	}
}

func TestPluginRenderPageDisappearsWhenRemoved(t *testing.T) {
	pages := []PluginRenderPage{pluginRenderPageFixture()}
	s := newTestShell(ShellDeps{Plugin: PluginDeps{
		RenderPages: func() []PluginRenderPage { return pages },
	}})
	s.ensurePluginContribs()
	s.openPluginRenderPage(s.pluginRenderPages[0])
	pages = nil
	s.refreshPluginContribs()
	if s.pluginRenderView != nil {
		t.Fatal("页面被移除后不应保留视图")
	}
	if s.page != pagePlugins {
		t.Fatalf("页面被移除后应回到插件管理页，实际 %v", s.page)
	}
}
