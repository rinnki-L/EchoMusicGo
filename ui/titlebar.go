package ui

// 自绘标题栏（阶段二，路线 B）。
//
// 窗口侧只改 WindowOptions：TitleBarStyle=TitleBarHiddenInset +
// HideWindowButtons=true（见 main.go）。这两个字段是 MyGo 的跨平台选项：
//
//   - HideWindowButtons 只隐藏系统按钮，阴影、圆角与四边（含顶边）的缩放
//     边缘都保留（window.go:123-130）；Windows 的 captionless 窗口仍走
//     newTopEdge，Linux 仍由 GTK/合成器给缩放边缘。
//   - TitleBarHiddenInset 在 macOS 是带 inset 的隐藏标题栏，Windows/Linux
//     等价于 TitleBarHidden（window.go:33-35）。
//
// 视图侧只用跨平台 API：Element.DragWindow（拖动 + 空白处双击最大化，
// ui/input.go:642-652）、Window.Minimize/ToggleMaximize/Close。窗口方法由
// main.go 以回调注入（ShellDeps.MinimizeWindow 等），ui 包不 import mygo
// 窗口层，保持依赖方向 ui → player → api 不变。
//
// 三平台按钮都在右侧：自绘一套统一外观，不再跟随各平台系统按钮布局。
// 关闭按钮最终走 Window.Close()，因此 main.go 的 OnClose（关闭到托盘）
// 仍是唯一决策点，没有被绕过。

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// titleBarHeight 与 WindowOptions.TitleBarHeight 保持一致：Windows 上
// captionless 窗口的顶边命中区按这个高度算，两边数值漂移会出现
// 「看得到拖不动」的错觉。
const titleBarHeight float32 = 46

// titleBar 画整条标题栏：左（后退/前进/刷新）+ 中间全局搜索 + 右（窗口按钮）。
// 整条 Row 都是拖动区；按钮与搜索框是交互元素，MyGo 的命中链会把指针
// 交给它们，空白处才是拖动/双击最大化。
func (s *Shell) titleBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Height(titleBarHeight).Padding(0, 10).Gap(4).
		Background(s.themeSurface(s.pal.bg)).DragWindow().Children(func() {
		if iconButton(c, iconBack, s.tr("后退"), s.tr("返回上一页")).Clicked() {
			s.navBack()
		}
		hasForward := len(s.forward) > 0
		var forwardBtn ui.Element
		if hasForward {
			forwardBtn = iconButton(c, iconForward, "前进", "前进到下一页")
		} else {
			forwardBtn = iconButtonMuted(c, iconForward, "前进", "没有可前进的页面")
		}
		if forwardBtn.Clicked() {
			s.navForward()
		}
		if iconButton(c, iconRefresh, s.tr("刷新当前页"), s.tr("重新加载当前页")).Clicked() {
			s.refreshPage()
		}

		// 任务中心入口：常驻标题栏，进行中的任务数写进悬停提示。
		taskTip := s.tr("任务中心")
		if n := s.activeTaskCount(); n > 0 {
			taskTip = fmt.Sprintf("%s（%d 个进行中）", s.tr("任务中心"), n)
		}
		if iconButton(c, iconTasks, s.tr("任务中心"), taskTip).Clicked() {
			s.navigate(pageTasks)
		}

		ui.Spacer(c).Grow(1)

		s.windowControls(c, t.Text)
	})
}

// windowControls 画最小化 / 最大化（还原）/ 关闭三个窗口按钮；color 是按钮
// 图标的底色（标题栏用主题文字色，Now Playing 用白色）。
func (s *Shell) windowControls(c *ui.Context, color ui.Color) {
	t := c.Theme()
	if iconButtonColor(c, iconMinimize, "最小化", "最小化到任务栏", color).Clicked() {
		s.minimizeWindow()
	}
	maxIcon := iconMaximize
	maxLabel := "最大化"
	if s.winMaximized {
		maxIcon = iconRestore
		maxLabel = "还原"
	}
	// MaximizeButton 让 Windows 11 的自绘最大化按钮也拿到 snap layouts
	// （ui/element.go:2157）；其它平台该标记不做事。
	maxBtn := iconButtonColor(c, maxIcon, maxLabel, maxLabel+"窗口", color).MaximizeButton()
	if maxBtn.Clicked() {
		s.toggleMaximizeWindow()
	}
	closeBtn := ui.ButtonBase(c).Width(28).Height(28).Padding(0).
		Radius(ControlRadius).Label("关闭窗口").Tooltip("关闭窗口（可在设置里改为关闭到托盘）")
	if closeBtn.Hovered() {
		closeBtn = closeBtn.Background(t.Danger)
	}
	closeBtn = closeBtn.Children(func() {
		ui.Icon(c, iconClose).Size(16, 16).TextColor(color)
	})
	if closeBtn.Clicked() {
		s.closeWindow()
	}
}

// SetWindowMaximized 由接线层在 OnMaximize/OnUnmaximize 里调用，
// 用来切换最大化按钮的图标（最大化 ↔ 还原）。
func (s *Shell) SetWindowMaximized(on bool) {
	s.update(func() { s.winMaximized = on })
}

// minimizeWindow / toggleMaximizeWindow / closeWindow 在依赖未接线时静默
// 返回（无窗口 Tester 下点这几个按钮不会 panic）。
func (s *Shell) minimizeWindow() {
	if s.deps.MinimizeWindow != nil {
		s.deps.MinimizeWindow()
	}
}

func (s *Shell) toggleMaximizeWindow() {
	if s.deps.ToggleMaximizeWindow != nil {
		s.deps.ToggleMaximizeWindow()
	}
}

func (s *Shell) closeWindow() {
	if s.deps.CloseWindow != nil {
		s.deps.CloseWindow()
	}
}
