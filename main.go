package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"probe/api/comment"
	"probe/api/import_playlist"
	"probe/api/user_video_collect"
	"probe/internal/version"
	"probe/services"
	"probe/store"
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
	st, p, mediaCtl := svc.st, svc.p, svc.mediaCtl
	playback, queue := svc.playback, svc.queue
	updateNowPlaying := svc.updateNowPlaying
	updater := svc.updater

	// ---- 窗口：主窗口 / 迷你播放器 / 桌面歌词 ----
	var app *appui.Shell
	var winMu sync.Mutex
	var miniWin, lyricWin *mygo.Window
	// newMainWindow 由 WhenReady 里赋值（建窗需要 App 就绪）；showMain 用它
	// 在窗口被销毁后重建。nil 表示还没就绪，此时静默返回即可。
	var newMainWindow func()

	showMain := func() {
		if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
			// 最小化状态 Show 不会还原，先 Restore；隐藏（关闭到托盘）时
			// Restore 是空操作。顺序固定为 Restore → Show → Focus，
			// 不能反着来，否则窗口可能已经可见但仍在最小化。
			if w.IsMinimized() {
				w.Restore()
			}
			w.Show()
			w.Focus()
			return
		}
		// 主窗被销毁（只可能发生在退出被取消之后）：重建一个并重新挂
		// 上同一份 Shell 状态，页/队列/播放器都不随窗口走，所以不丢。
		if create := newMainWindow; create != nil {
			create()
		}
	}

	toggleMini := func() {
		winMu.Lock()
		defer winMu.Unlock()
		created := false
		if miniWin == nil {
			created = true
			mx, my := placeWindow(miniWidth, miniHeight, anchorBottomRight)
			miniWin = mygo.NewWindow(mygo.WindowOptions{
				Title:          "echo-music-go mini",
				Width:          miniWidth,
				Height:         miniHeight,
				UseContentSize: true,
				Frameless:      true,
				X:              mx, Y: my,
				DisableResize: true,
				AlwaysOnTop:   true,
				SkipTaskbar:   true, // 与歌词窗一致：Wayland 下只有 overlay 层能真正置顶
				Content:       mygoui.View(appui.MiniView(app)),
			})
			wins.add(miniWin)
		}
		// NewWindow 默认已经显示；刚创建时不能再走下面的 IsVisible 分支，
		// 否则第一次切换会立刻把自己藏起来。
		if created {
			return
		}
		if miniWin.IsVisible() {
			miniWin.Hide()
			return
		}
		miniWin.Show()
	}

	toggleDesktopLyrics := func() {
		winMu.Lock()
		defer winMu.Unlock()
		created := false
		if lyricWin == nil {
			created = true
			lx, ly := placeWindow(lyricsWidth, lyricsHeight, anchorBottomCenter)
			lyricWin = mygo.NewWindow(mygo.WindowOptions{
				Title:          "echo-music-go lyrics",
				Width:          lyricsWidth,
				Height:         lyricsHeight,
				UseContentSize: true,
				Frameless:      true,
				Transparent:    true,
				AlwaysOnTop:    true,
				SkipTaskbar:    true,
				X:              lx, Y: ly,
				DisableResize: true,
				// 视图自带拖动区与关闭按钮，这里不再包一层。
				Content: mygoui.View(appui.DesktopLyricsView(app)),
			})
			wins.add(lyricWin)
		}
		if created {
			return
		}
		if lyricWin.IsVisible() {
			lyricWin.Hide()
			return
		}
		lyricWin.Show()
		// Wayland 下 keep-above 会被忽略，只有 gtk-layer-shell 的 overlay
		// 层能真正压在其他窗口上；没有该库时每次显示都再声明一次。
		lyricWin.SetAlwaysOnTop(true)
	}

	// 面板/托盘共用的播放控制。播放用的 ctx 必须长生命周期（S1：Open 的
	// ctx 贯穿整个流的读取期），所以统一用 Background。
	playCtx := context.Background()
	togglePlay := func() {
		if p.Playing() {
			p.Pause()
			return
		}
		if p.Duration() > 0 && p.Position() < p.Duration() {
			p.Play()
			return
		}
		if err := playback.PlayCurrent(playCtx); err != nil {
			log.Printf("继续播放失败: %v", err)
		}
	}
	nextTrack := func() {
		song, ok := queue.Next()
		if !ok {
			return
		}
		if err := playback.Play(playCtx, song); err != nil {
			log.Printf("下一首播放失败: %v", err)
		}
		updateNowPlaying(song)
	}
	prevTrack := func() {
		song, ok := queue.Prev()
		if !ok {
			return
		}
		if err := playback.Play(playCtx, song); err != nil {
			log.Printf("上一首播放失败: %v", err)
		}
		updateNowPlaying(song)
	}
	// 媒体键 / 系统媒体面板：播放、暂停、停止、定位、切歌。
	if mediaCtl != nil {
		mediaCtl.OnCommand(func(cmd string, pos time.Duration) {
			switch cmd {
			case services.MediaCmdPlay:
				p.Play()
			case services.MediaCmdPause:
				p.Pause()
			case services.MediaCmdStop:
				p.Stop()
			case services.MediaCmdSeek:
				p.Seek(pos)
			case services.MediaCmdNext:
				nextTrack()
			case services.MediaCmdPrevious:
				prevTrack()
			}
		})
	}

	// quit 是唯一真正的退出路径（托盘「退出」、Ctrl+Q、关闭即退出）。
	// 只做两件事：标记退出（解除主窗 OnClose 拦截）并请求 App.Quit。
	// 停播放器、销毁托盘放在 OnWillQuit——那条路径也覆盖系统信号
	// （SIGINT/SIGTERM 直接走 App.Quit，不经过这里），且只有在退出
	// 确实进行到那一步时才动音频设备，退出被取消时音乐不断。
	quit := func() {
		quitting.Store(true)
		mygo.App.Quit()
	}

	// closeToTrayPref 是「用户设置」与「托盘可用」的合成结果；没有托盘时
	// 一律按关闭即退出，避免把窗口藏进不存在的地方。
	closeToTrayPref := func() bool {
		prefs, err := store.LoadPreferences(st)
		if err != nil {
			// 读不到偏好按缺省值（开启）处理，但托盘不可用时仍然退出。
			return trayAvailable.Load()
		}
		return effectiveCloseToTray(prefs.CloseToTray, trayAvailable.Load())
	}

	// handleMainClose 是主窗关闭请求的唯一决策点，返回是否已拦截。
	// 与 closepolicy.go 的 decideClose 一一对应，便于单测。
	handleMainClose := func() bool {
		if quitting.Load() {
			return false // 退出流程中：放行默认关闭
		}
		switch decideClose(closeToTrayPref()) {
		case closeToTray:
			if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
				w.Hide()
			}
			return true
		default:
			// 不拦截：本次关闭照常销毁主窗，quit 负责停播放器并结束进程。
			quit()
			return false
		}
	}

	app = appui.NewShell(buildShellDeps(svc, shellHandlers{
		toggleMini:          toggleMini,
		toggleDesktopLyrics: toggleDesktopLyrics,
		showMain:            showMain,
		quit:                quit,
	}))

	mygo.App.WhenReady(func() {
		// 主窗的创建收成一个闭包：首次创建与「退出被取消后重建」共用
		// 同一条路径，避免两套窗口选项漂移。
		newMainWindow = func() {
			w := mygo.NewWindow(mainWindowOptions(mygoui.View(appui.ShellView(app))))
			// 自绘的最大化按钮要跟着窗口状态换图标（最大化 ↔ 还原）。
			w.OnMaximize(func() { app.SetWindowMaximized(true) })
			w.OnUnmaximize(func() { app.SetWindowMaximized(false) })
			w.OnMinimize(func() { app.SetWindowMaximized(w.IsMaximized()) })
			// OnClose 是「关主窗」的唯一入口（关闭按钮、Ctrl+W、wmctrl 等
			// 都走它）：PreventDefault 即取消销毁，改隐藏到托盘。
			w.OnClose(func(e *mygo.CloseEvent) {
				if handleMainClose() {
					e.PreventDefault()
				}
			})
			wins.add(w)
			mainWin.Store(w)
			// 状态持久化可能把窗口恢复成最大化；同步一次按钮图标。
			app.SetWindowMaximized(w.IsMaximized())
		}
		newMainWindow()

		// 注册全局快捷键（应用在后台也生效）。冲突/未绑定只记录不崩溃，
		// 设置页「快捷键」区会显示 ⚠ 原因（Wayland 走 XDG portal，用户可拒绝）。
		for _, spec := range []struct {
			acc, desc string
			fn        func()
		}{
			{"CmdOrCtrl+Shift+Space", "播放 / 暂停", togglePlay},
			{"CmdOrCtrl+Shift+Left", "上一首", prevTrack},
			{"CmdOrCtrl+Shift+Right", "下一首", nextTrack},
			{"CmdOrCtrl+Shift+M", "显示主界面", showMain},
		} {
			acc := spec.acc
			info := appui.ShortcutInfo{Accelerator: acc, Description: spec.desc}
			globalShortcutMu.Lock()
			idx := len(globalShortcutInfos)
			globalShortcutInfos = append(globalShortcutInfos, info)
			globalShortcutMu.Unlock()
			setConflict := func(msg string) {
				globalShortcutMu.Lock()
				globalShortcutInfos[idx].Conflict = msg
				globalShortcutMu.Unlock()
			}
			err := mygo.GlobalShortcut.RegisterWith(acc, mygo.GlobalShortcutOptions{
				Description: spec.desc,
				OnKeys: func(keys string) {
					if keys == "" {
						setConflict("桌面未绑定（可能被拒绝或冲突）")
					}
				},
			}, spec.fn)
			if err != nil {
				setConflict(strings.SplitN(err.Error(), "\n", 2)[0])
				log.Printf("全局快捷键 %s 注册失败: %v", acc, err)
			}
		}

		// 有监听器时 MyGo 不再在「最后一个窗口关闭」时自动退出
		// （app.go:343-352）：迷你窗/歌词窗是顶层窗，主窗关掉后
		// len(Windows()) 可能非 0，但用户要的是进程留着；没有监听器
		// 时又会在辅助窗全关后偷偷退出。这里显式接管：只要还在跑，
		// 就不因为「窗口数归零」退出——真正的退出只走 quit()。
		mygo.App.OnWindowAllClosed(func() {
			if quitting.Load() {
				return
			}
			log.Printf("所有窗口已关闭，应用留在托盘运行（托盘菜单「退出」可结束）")
		})

		// 系统信号（SIGINT/SIGTERM）走 App.Quit() → OnBeforeQuit →
		// 逐窗 OnClose。必须先在这里把 quitting 置位，否则主窗的 OnClose
		// 会把「信号退出」也当成关窗而拦下来，prepareQuit 返回 false，
		// 进程退不掉。
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
			quitting.Store(true)
		})
		// 所有窗口已关闭、事件循环即将停止：这里才停播放器并销毁托盘，
		// 早于此刻退出仍可能被取消，不该提前停掉音乐。
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			p.Close()
			if tray := trayPtr.Load(); tray != nil {
				tray.Destroy()
				trayPtr.Store(nil)
			}
		})
		// 退出被取消时复位，否则此后关主窗就再也留不住托盘。
		mygo.App.OnQuitCanceled(func() {
			if quitting.Swap(false) {
				log.Printf("退出被取消，继续运行")
			}
		})

		warnOverlaySupport()
		openDevWindows(toggleMini, toggleDesktopLyrics)

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID: "main", Icon: trayIcon, ToolTip: "echo-music-go",
		})
		if err != nil {
			// 没有托盘就不能「隐藏到托盘」：关闭偏好降级为关闭即退出，
			// 否则窗口会藏进一个不存在的地方，用户找不回来。
			log.Printf("托盘创建失败（关闭主窗口将直接退出）: %v", err)
			return
		}
		trayAvailable.Store(true)
		trayPtr.Store(tray)
		tray.OnClick(showMain)
		tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{ID: "show", Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { showMain() }},
			{Type: mygo.MenuItemSeparator},
			{ID: "toggle", Label: "播放 / 暂停", Click: func(*mygo.MenuItem, *mygo.Window) {
				togglePlay()
				updater(func() {})
			}},
			{ID: "prev", Label: "上一首", Click: func(*mygo.MenuItem, *mygo.Window) {
				prevTrack()
				updater(func() {})
			}},
			{ID: "next", Label: "下一首", Click: func(*mygo.MenuItem, *mygo.Window) {
				nextTrack()
				updater(func() {})
			}},
			{Type: mygo.MenuItemSeparator},
			{ID: "mini", Label: "迷你播放器", Click: func(*mygo.MenuItem, *mygo.Window) { toggleMini() }},
			{ID: "lyrics", Label: "桌面歌词", Click: func(*mygo.MenuItem, *mygo.Window) { toggleDesktopLyrics() }},
			{Type: mygo.MenuItemSeparator},
			{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { quit() }},
		}))
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// parseUintID 把上游的十进制文本 ID 解析成数字；空/非数字/0 都按不可用处理
// （与 ui 层 parseAlbumID 同一口径，但这里用于接线层，不引入 ui 的展示类型）。
func parseUintID(raw string) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

func aboutString() string {
	return version.Display()
}

// formatCloudSize 把云盘文件字节数渲染成 B/KB/MB/GB（1024 进制，一位小数）。
// nil 或 0 返回空串，界面上不显示「0 B」这种噪声。
func formatCloudSize(size *uint64) string {
	if size == nil || *size == 0 {
		return ""
	}
	n := *size
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// 窗口落位：Wayland 下应用不能自己定位窗口（合成器决定），但 X11/Windows/
// macOS 能。这里按主屏工作区给出初始位置，Wayland 会忽略 X/Y。
// 辅助窗口不设 StateKey：尺寸由这里决定，旧状态会把它覆盖回旧值。
//
// 辅助窗口尺寸。迷你窗按内容高度给足（标题 24 + 主体 56 + 进度 18 + 内边距），
// 否则进度条会被裁掉。
const (
	miniWidth    = 380
	miniHeight   = 168
	lyricsWidth  = 900
	lyricsHeight = 120
)

type windowAnchor int

const (
	anchorBottomRight windowAnchor = iota
	anchorBottomCenter
)

func placeWindow(width, height int, anchor windowAnchor) (int, int) {
	area := mygo.Screen.PrimaryDisplay().WorkArea
	x := area.X + (area.Width-width)/2
	y := area.Y + area.Height - height - 24
	if anchor == anchorBottomRight {
		x = area.X + area.Width - width - 24
		// 迷你窗叠在歌词窗上方：两者都在底部时默认会完全重叠。
		y = area.Y + area.Height - height - 24 - lyricsHeight - 12
	}
	if x < area.X {
		x = area.X
	}
	if y < area.Y {
		y = area.Y
	}
	return x, y
}

// warnOverlaySupport 在 Wayland 且缺少 gtk-layer-shell 时提示一次：
// 没有它，桌面歌词/迷你窗的“置顶”会被合成器忽略（MyGo 只有 overlay 层能压住其他窗口）。
func warnOverlaySupport() {
	isWayland := os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland"
	if msg, ok := overlaySupportHint(isWayland, layerShellPresent()); ok {
		log.Printf("%s", msg)
	}
}

// layerShellPresent 检查常见发行版路径下是否存在 gtk-layer-shell 动态库
// （Arch/Cachy 在 /usr/lib，Debian/Ubuntu 在 /usr/lib/<triplet>）。
func layerShellPresent() bool {
	for _, p := range []string{
		"/usr/lib/libgtk-layer-shell.so.0",
		"/usr/lib/x86_64-linux-gnu/libgtk-layer-shell.so.0",
		"/usr/lib/aarch64-linux-gnu/libgtk-layer-shell.so.0",
	} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// overlaySupportHint 是纯函数：仅当「Wayland 且缺库」时返回提示与 true。
func overlaySupportHint(isWayland, libPresent bool) (string, bool) {
	if !isWayland || libPresent {
		return "", false
	}
	return "提示：Wayland 下未找到 libgtk-layer-shell.so.0，桌面歌词/迷你窗无法真正置顶" +
		"（会退化为普通窗口）；安装后重启即可——Arch/Cachy: sudo pacman -S gtk-layer-shell；" +
		"Debian/Ubuntu: sudo apt install libgtk-layer-shell0", true
}

// openDevWindows 让开发期用环境变量直接开辅助窗口，免去每次点托盘：
//
//	ECHO_DEV_WINDOWS=mini,lyrics go run .
//
// 生产使用不设该变量，行为不变。
func openDevWindows(toggleMini, toggleLyrics func()) {
	spec := os.Getenv("ECHO_DEV_WINDOWS")
	if spec == "" {
		return
	}
	for _, name := range strings.Split(spec, ",") {
		switch strings.TrimSpace(name) {
		case "mini":
			toggleMini()
			log.Printf("开发模式：已打开迷你播放器")
		case "lyrics", "desktop-lyrics":
			toggleLyrics()
			log.Printf("开发模式：已打开桌面歌词")
		}
	}
}

// importTaskRow 把 import_playlist.ImportTask 映射成界面 view model。
func importTaskRow(t *import_playlist.ImportTask) *appui.ImportTaskRow {
	if t == nil {
		return nil
	}
	row := &appui.ImportTaskRow{
		Title: t.Title, Message: t.Message,
		Status: t.Status, Total: t.Total, Matched: t.Matched,
		Imported: t.Imported, Missed: t.Missed,
	}
	if t.TaskID != nil {
		row.TaskID = *t.TaskID
	}
	if t.CloudListID != nil {
		row.CloudListID = *t.CloudListID
	}
	return row
}

// commentResource 把界面用的资源字符串映射成 api/comment.Resource。
func commentResource(resource string) comment.Resource {
	switch resource {
	case "album":
		return comment.ResourceAlbum
	case "playlist":
		return comment.ResourcePlaylist
	default:
		return comment.ResourceMusic
	}
}

// pickMVHash 从收藏视频的 variants 里挑一个可播 hash（优先 fhd/hd/qhd/sd/ld，再 mv）。
func pickMVHash(variants []user_video_collect.VideoVariant) string {
	for _, q := range []string{"fhd", "hd", "qhd", "sd", "ld", "mv"} {
		for _, v := range variants {
			if v.Quality == q && v.Hash != nil && *v.Hash != "" {
				return *v.Hash
			}
		}
	}
	return ""
}
