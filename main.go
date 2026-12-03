package main

import (
	_ "embed"
	"log"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"

	appui "probe/ui"
)

// trayIcon 是任务栏/菜单栏图标（由 resources/icon.webp 转出的 32×32 PNG）。
//
//go:embed resources/tray-icon.png
var trayIcon []byte

// windowRegistry 保存所有已创建的窗口，updater 需要把重绘送到每一个。
type windowRegistry struct {
	mu   sync.Mutex
	list []*mygo.Window
}

var wins windowRegistry

// 全局快捷键注册结果：WhenReady 里注册后写入，设置页读取（冲突提示）。
var (
	globalShortcutMu    sync.Mutex
	globalShortcutInfos []appui.ShortcutInfo
)

func (w *windowRegistry) add(win *mygo.Window) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.list = append(w.list, win)
}

// toggleFullscreen 切换第一个存活窗口的全屏（MyGo 公开 Window.ToggleFullScreen）。
func (w *windowRegistry) toggleFullscreen() {
	w.mu.Lock()
	list := append([]*mygo.Window(nil), w.list...)
	w.mu.Unlock()
	for _, win := range list {
		if win != nil && !win.IsDestroyed() {
			win.ToggleFullScreen()
			return
		}
	}
}

func (w *windowRegistry) update(fn func()) {
	w.mu.Lock()
	list := append([]*mygo.Window(nil), w.list...)
	w.mu.Unlock()
	for _, win := range list {
		if win != nil && !win.IsDestroyed() {
			win.Update(fn)
			return // 一次 Update 即可：所有窗口共享同一个视图状态，各自会重绘。
		}
	}
	fn()
}

var mainWin atomic.Pointer[mygo.Window]

// quitting 标记「已经在退出」：此后主窗的 OnClose 不再拦截，让默认动作
// 销毁窗口；退出被取消时（OnQuitCanceled）复位，否则以后关窗就再也留不住。
var quitting atomic.Bool

// trayAvailable 记录托盘是否真的建起来了。没有托盘就没有「留在托盘」，
// 关闭偏好必须降级为「关闭即退出」，否则窗口会藏进一个不存在的地方。
var trayAvailable atomic.Bool

// trayPtr 供退出时销毁图标（进程结束时部分桌面环境会留下残影）。
var trayPtr atomic.Pointer[mygo.Tray]

// mainWindowOptions 为自绘标题栏挑选各平台最合适的窗口选项。
//
// 目标是三平台都只有一个标题栏、都能拖动/双击最大化、都能从边缘缩放：
//
//   - Windows / macOS：TitleBarStyle=HiddenInset + HideWindowButtons=true。
//     系统只隐藏按钮，保留阴影、圆角与四边（含顶边）的缩放边缘
//     （mygo window.go:123-130），Windows 11 的自绘最大化按钮还能拿到
//     snap layouts（Element.MaximizeButton）。
//
//   - Linux：KDE/KWin 这类「偏好服务端装饰」的合成器会为自己的窗口保留
//     标题栏；HideWindowButtons 只藏 GTK 按钮，系统标题栏仍在，结果就是
//     系统标题栏 + 自绘标题栏重复（2026-12-01 本机 KDE Wayland 实测，见
//     /tmp/opencode/ui-phase2-duplicate.png）。所以 Linux 改走 MyGo 的
//     Frameless：它在 Wayland 上向合成器声明 CSD（public API，不调用
//     internal/linux），由 GTK 画阴影、边框和缩放边缘；X11 下拖动/双击
//     最大化同样由 DragWindow 负责。
//
//     v0.10.0 里这是真限制，不是用法问题。上游已修未发版：PR #2154
//     （https://github.com/egoist/mygo/pull/2154，修 issue #2153）让偏好
//     服务端装饰的合成器也能隐藏系统标题栏。发版后可重估 Linux 这条分支：
//     改用 TitleBarHiddenInset + HideWindowButtons + GTK 原生窗口按钮
//     （Theme.SetGTKCSS 调 button.titlebutton），换取系统阴影、圆角与
//     四边（含顶边）缩放边缘，Frameless 只留作旧版回退。
//
// 两条分支都只用 mygo.WindowOptions 的公开字段，ui 层与平台代码零耦合。
func mainWindowOptions(content mygo.Content) mygo.WindowOptions {
	opts := mygo.WindowOptions{
		Title:     "echo-music-go",
		Width:     1100,
		Height:    720,
		MinWidth:  640,
		MinHeight: 480,
		StateKey:  "main",
		Content:   content,
	}
	if runtime.GOOS == "linux" {
		// 不能同时设 TitleBarStyle：Linux 上「隐藏标题栏 + 合成器服务端
		// 装饰」会保留合成器标题栏，正是要避免的重复。
		opts.Frameless = true
		return opts
	}
	opts.TitleBarStyle = mygo.TitleBarHiddenInset
	opts.HideWindowButtons = true
	opts.TitleBarHeight = 46 // 与 ui.titleBarHeight 一致
	return opts
}

func main() {
	svc, cleanup := newAppServices()
	defer cleanup()
	d := newDesktop(svc)
	d.setupPlaybackCallbacks()
	d.buildShell()
	mygo.App.WhenReady(d.whenReady)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
