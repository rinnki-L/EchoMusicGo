package main

import (
	_ "embed"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater/native"

	"probe/internal/diag"
	"probe/internal/platform"
	appui "probe/ui"
)

// trayIcon 是任务栏/菜单栏图标（由 resources/icon.png 缩出的 32×32 PNG）。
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

// updatePluginReady 在 main 里 mygo.Use(native.Plugin) 之后置位。buildShellDeps
// 也被单元测试直接调用（TestCloseChoiceWiring），那时插件没启用，插件的
// 包级函数会 panic；接线层据此把更新相关 deps 留空。
var updatePluginReady atomic.Bool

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
	// 致命信号捕获：SIGSEGV/SIGABRT/SIGFPE 等落一条最小 crash 记录后按原样终止。
	// 纯 Go 下真实内存故障先转 panic（走 ui 的 RecoverFrame），这里覆盖外部投递
	// 的致命信号；不做原生 minidump（见 internal/diag/signal_unix.go）。
	stopSignals := diag.InstallFatalSignalHandler()
	defer stopSignals()

	// 单实例：以数据目录内的 flock 保证每用户仅一个进程；第二个进程把激活/链接
	// 转发给主进程后退出。必须在打开 store / SQLite / 日志之前取得。
	openURL := platform.ExtractOpenURL(os.Args[1:])
	startHidden := platform.HasAutostartFlag(os.Args[1:])
	dataDir, dirErr := platform.DataDir()
	var instance *platform.Instance
	if dirErr == nil {
		res, inst, ierr := platform.Acquire(dataDir, openURL)
		switch {
		case ierr != nil:
			log.Printf("platform: 单实例获取失败，继续启动: %v", ierr)
		case res == platform.Activated:
			return // 已有实例并已聚焦/转发，本进程退出
		default:
			instance = inst
			defer instance.Close()
		}
	}
	// 注册 echomusic:// scheme（Linux 写用户级 .desktop + 尽力 xdg-mime），
	// 失败只记日志不影响启动。
	if exe, exeErr := os.Executable(); exeErr == nil {
		if rerr := platform.RegisterURLScheme(exe); rerr != nil {
			log.Printf("platform: URL scheme 注册跳过: %v", rerr)
		}
	}

	// 自更新交给 MyGo 的 updater 插件（native.UI 窗口）：启动 10 秒后与每
	// 24 小时查一次 GitHub Releases 的签名清单，下载、校验、替换后重启。
	// 签名公钥进 mygo.json 的 updates，私钥只在 CI（CI 用 -ldflags 把 feed
	// 与公钥编进二进制）；开发构建与包管理器安装的副本 Enabled=false，插件
	// 只说明原因，不后台检查。设置页另有状态与开关（ui/update.go）。
	mygo.Use(native.Plugin)
	updatePluginReady.Store(true)
	// 常驻内存策略：封面位图首帧后释放 CPU 像素（ui/cover.go），常驻堆只剩
	// 小对象；这里把 GC 目标收到 1.5×live，并用 96 MiB 软上限兜底。两者只改
	// 回收时机，不改任何渲染结果；窗口藏到托盘/最小化时另有一次 FreeOSMemory。
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(96 << 20)
	svc, cleanup := newAppServices()
	defer cleanup()
	d := newDesktop(svc)
	d.startHidden = startHidden
	svc.requestQuit = d.quit // 睡眠定时的「退出应用」动作接真正的退出路径
	d.setupPlaybackCallbacks()
	d.buildShell()
	// 第二实例转发的激活/链接：把主窗拉起并聚焦；链接内容脱敏后记日志（深链动作
	// 暂未实现，仅聚焦）。
	if instance != nil {
		instance.OnActivate(func(url string) {
			wins.update(func() {
				d.showMain()
				if url != "" {
					log.Printf("platform: 收到链接: %s", diag.Redact(url))
				}
			})
		})
	}
	mygo.App.WhenReady(d.whenReady)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
