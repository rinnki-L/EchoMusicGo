package main

// 桌面壳装配：主窗、迷你播放器、桌面歌词、播放控制、托盘菜单、全局快捷键
// 与应用生命周期事件。服务层由 appServices（services_setup.go）提供，
// ShellDeps 由 buildShellDeps（wiredeps.go）装配；本文件只管「窗口/托盘」。
//
// 从 main() 搬出来后，main() 只剩 newAppServices → newDesktop → buildShell →
// WhenReady → Run 的启动骨架。

import (
	"context"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"probe/services"
	"probe/store"
	appui "probe/ui"
)

// desktop 是窗口/托盘/生命周期的装配状态。
type desktop struct {
	svc *appServices

	app           *appui.Shell
	winMu         sync.Mutex
	miniWin       *mygo.Window
	lyricWin      *mygo.Window
	newMainWindow func()
	// closePrompting 防止首次关窗提示被重复点出。
	closePrompting atomic.Bool
}

func newDesktop(svc *appServices) *desktop { return &desktop{svc: svc} }

// setupPlaybackCallbacks 接上系统媒体控制（MPRIS/SMTC/MPNowPlaying）的命令。
func (d *desktop) setupPlaybackCallbacks() {
	if m := d.svc.mediaCtl; m != nil {
		m.OnCommand(func(cmd string, pos time.Duration) {
			switch cmd {
			case services.MediaCmdPlay:
				d.svc.p.Play()
			case services.MediaCmdPause:
				d.svc.p.Pause()
			case services.MediaCmdStop:
				d.svc.p.Stop()
			case services.MediaCmdSeek:
				d.svc.p.Seek(pos)
			case services.MediaCmdNext:
				d.nextTrack()
			case services.MediaCmdPrevious:
				d.prevTrack()
			}
		})
	}
}

// showMain 显示主窗；被销毁（退出被取消后）则重建。
func (d *desktop) showMain() {
	if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
		// Wayland 下 IsMinimized 可能仍报 false（窗口被合成器最小化），
		// 因此无条件 Restore：对未最小化的窗口是空操作，却能保证
		// 全局快捷键「显示主界面」真的把窗口从最小化状态拉起。
		// Wayland 合成器可能把窗口最小化而不让 GTK 的 IsMinimized 变真，
		// 单靠 Restore/Present 拉不起来；先 Hide 再 Show 强制重新映射。
		w.Restore()
		w.Hide()
		w.Show()
		w.Focus()
		return
	}
	// 主窗被销毁（只可能发生在退出被取消之后）：重建一个并重新挂
	// 上同一份 Shell 状态，页/队列/播放器都不随窗口走，所以不丢。
	if create := d.newMainWindow; create != nil {
		create()
	}
}

func (d *desktop) toggleMini() {
	d.winMu.Lock()
	defer d.winMu.Unlock()
	created := false
	if d.miniWin == nil {
		created = true
		mx, my := placeWindow(miniWidth, miniHeight, anchorBottomRight)
		d.miniWin = mygo.NewWindow(mygo.WindowOptions{
			Title:          "echo-music-go mini",
			Width:          miniWidth,
			Height:         miniHeight,
			UseContentSize: true,
			Frameless:      true,
			X:              mx, Y: my,
			DisableResize: true,
			AlwaysOnTop:   true,
			SkipTaskbar:   true, // 与歌词窗一致：Wayland 下只有 overlay 层能真正置顶
			Content:       mygoui.View(appui.MiniView(d.app)),
		})
		wins.add(d.miniWin)
	}
	// NewWindow 默认已经显示；刚创建时不能再走下面的 IsVisible 分支，
	// 否则第一次切换会立刻把自己藏起来。
	if created {
		return
	}
	if d.miniWin.IsVisible() {
		d.miniWin.Hide()
		return
	}
	d.miniWin.Show()
}

func (d *desktop) toggleDesktopLyrics() {
	d.winMu.Lock()
	defer d.winMu.Unlock()
	created := false
	if d.lyricWin == nil {
		created = true
		w, h := lyricsWidth, lyricsHeight
		if prefs, err := store.LoadPreferences(d.svc.st); err == nil {
			if prefs.DesktopLyricWidth > 0 {
				w = prefs.DesktopLyricWidth
			}
			if prefs.DesktopLyricHeight > 0 {
				h = prefs.DesktopLyricHeight
			}
		}
		lx, ly := placeWindow(w, h, anchorBottomCenter)
		d.lyricWin = mygo.NewWindow(mygo.WindowOptions{
			Title:          "echo-music-go lyrics",
			Width:          w,
			Height:         h,
			MinWidth:       320,
			MinHeight:      160,
			UseContentSize: true,
			Frameless:      true,
			Transparent:    true,
			AlwaysOnTop:    true,
			SkipTaskbar:    true,
			X:              lx, Y: ly,
			DisableResize: true,
			// 视图自带拖动区与关闭按钮，这里不再包一层。
			Content: mygoui.View(appui.DesktopLyricsView(d.app)),
		})
		wins.add(d.lyricWin)
	}
	if created {
		return
	}
	if d.lyricWin.IsVisible() {
		d.lyricWin.Hide()
		return
	}
	d.lyricWin.Show()
	// Wayland 下 keep-above 会被忽略，只有 gtk-layer-shell 的 overlay
	// 层能真正压在其他窗口上；没有该库时每次显示都再声明一次。
	d.lyricWin.SetAlwaysOnTop(true)
}

// togglePlay 是面板/托盘共用的播放控制。播放用的 ctx 必须长生命周期（S1：
// Open 的 ctx 贯穿整个流的读取期），所以统一用 Background。
func (d *desktop) togglePlay() {
	p := d.svc.p
	if p.Playing() {
		p.Pause()
		return
	}
	if p.Duration() > 0 && p.Position() < p.Duration() {
		p.Play()
		return
	}
	if err := d.svc.playback.PlayCurrent(context.Background()); err != nil {
		log.Printf("继续播放失败: %v", err)
	}
}

func (d *desktop) nextTrack() {
	song, ok := d.svc.queue.Next()
	if !ok {
		return
	}
	if err := d.svc.playback.Play(context.Background(), song); err != nil {
		log.Printf("下一首播放失败: %v", err)
	}
	d.svc.updateNowPlaying(song)
}

func (d *desktop) prevTrack() {
	song, ok := d.svc.queue.Prev()
	if !ok {
		return
	}
	if err := d.svc.playback.Play(context.Background(), song); err != nil {
		log.Printf("上一首播放失败: %v", err)
	}
	d.svc.updateNowPlaying(song)
}

// quit 是唯一真正的退出路径（托盘「退出」、Ctrl+Q、关闭即退出）。
// 只做两件事：标记退出（解除主窗 OnClose 拦截）并请求 App.Quit。
// 停播放器、销毁托盘放在 OnWillQuit——那条路径也覆盖系统信号
// （SIGINT/SIGTERM 直接走 App.Quit，不经过这里），且只有在退出
// 确实进行到那一步时才动音频设备，退出被取消时音乐不断。
func (d *desktop) quit() {
	quitting.Store(true)
	mygo.App.Quit()
}

// closeToTrayPref 是「用户设置」与「托盘可用」的合成结果；没有托盘时
// 一律按关闭即退出，避免把窗口藏进不存在的地方。
func (d *desktop) closeToTrayPref() bool {
	prefs, err := store.LoadPreferences(d.svc.st)
	if err != nil {
		// 读不到偏好按缺省值（直接关闭）处理，但托盘不可用时仍然退出。
		return false
	}
	return effectiveCloseToTray(prefs.CloseToTray, trayAvailable.Load())
}

// handleMainClose 是主窗关闭请求的唯一决策点，返回是否已拦截。
// 与 closepolicy.go 的 decideClose 一一对应，便于单测。
func (d *desktop) handleMainClose() bool {
	if quitting.Load() {
		return false // 退出流程中：放行默认关闭
	}
	// 第一次关闭且托盘可用：让用户选择「最小化到托盘 / 直接关闭」，并记住。
	if trayAvailable.Load() {
		if prefs, err := store.LoadPreferences(d.svc.st); err == nil && !prefs.CloseChoiceMade {
			return d.promptCloseChoice()
		}
	}
	switch decideClose(d.closeToTrayPref()) {
	case closeToTray:
		if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
			w.Hide()
		}
		return true
	default:
		// 不拦截：本次关闭照常销毁主窗，quit 负责停播放器并结束进程。
		d.quit()
		return false
	}
}

// promptCloseChoice 打开应用内询问框；先拦下本次关闭，选择后隐藏或退出。
func (d *desktop) promptCloseChoice() bool {
	if !d.closePrompting.CompareAndSwap(false, true) {
		return true
	}
	if d.app != nil {
		d.app.ShowClosePrompt()
	}
	return true
}

// finishClosePrompt 处理询问框选择：记住选择，再隐藏到托盘或退出。
func (d *desktop) finishClosePrompt(minimize bool) {
	d.closePrompting.Store(false)
	d.saveCloseChoice(minimize)
	if minimize {
		if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
			w.Hide()
		}
		return
	}
	d.quit()
}

// saveCloseChoice 记住首次关窗的选择，并同步设置页开关。
func (d *desktop) saveCloseChoice(toTray bool) {
	prefs, err := store.LoadPreferences(d.svc.st)
	if err != nil {
		prefs = store.DefaultPreferences()
	}
	prefs.CloseToTray = toTray
	prefs.CloseChoiceMade = true
	if err := store.SavePreferences(d.svc.st, prefs); err != nil {
		log.Printf("保存关窗选择失败: %v", err)
	}
	if d.app != nil {
		d.app.SetCloseToTray(toTray)
	}
}

// buildShell 装配 Shell（依赖 buildShellDeps 与服务层）。
func (d *desktop) buildShell() {
	d.app = appui.NewShell(buildShellDeps(d.svc, shellHandlers{
		toggleMini:           d.toggleMini,
		toggleDesktopLyrics:  d.toggleDesktopLyrics,
		showMain:             d.showMain,
		quit:                 d.quit,
		applyGlobalShortcuts: d.applyGlobalShortcuts,
		resizeDesktopLyrics:  d.resizeDesktopLyrics,
		closeChoice:          d.finishClosePrompt,
		saveDesktopLyricSize: d.saveDesktopLyricSize,
	}))
}

// resizeDesktopLyrics 由 UI 的右下角拖动柄调用。
func (d *desktop) resizeDesktopLyrics(w, h int) {
	d.winMu.Lock()
	defer d.winMu.Unlock()
	if d.lyricWin != nil && !d.lyricWin.IsDestroyed() {
		d.lyricWin.SetSize(w, h)
	}
}

// saveDesktopLyricSize 在拖动结束时记住窗口尺寸。
func (d *desktop) saveDesktopLyricSize(w, h int) {
	prefs, err := store.LoadPreferences(d.svc.st)
	if err != nil {
		prefs = store.DefaultPreferences()
	}
	prefs.DesktopLyricWidth = w
	prefs.DesktopLyricHeight = h
	if err := store.SavePreferences(d.svc.st, prefs); err != nil {
		log.Printf("保存桌面歌词尺寸失败: %v", err)
	}
}

// applyGlobalShortcuts 重注册全局快捷键：先全部注销，再按启用开关与绑定表注册。
func (d *desktop) applyGlobalShortcuts(enabled bool, _ map[string]string) {
	mygo.GlobalShortcut.UnregisterAll()
	globalShortcutMu.Lock()
	globalShortcutInfos = nil
	globalShortcutMu.Unlock()
	if !enabled {
		return
	}
	for _, b := range d.app.GlobalShortcutBindings() {
		bb := b
		globalShortcutMu.Lock()
		idx := len(globalShortcutInfos)
		globalShortcutInfos = append(globalShortcutInfos, appui.ShortcutInfo{
			Accelerator: strings.ReplaceAll(bb.Accelerator, "CmdOrCtrl", "Ctrl"),
			Description: bb.Description,
		})
		globalShortcutMu.Unlock()
		setConflict := func(msg string) {
			globalShortcutMu.Lock()
			globalShortcutInfos[idx].Conflict = msg
			globalShortcutMu.Unlock()
			if d.app != nil {
				d.svc.updater(func() {})
			}
		}
		err := mygo.GlobalShortcut.RegisterWith(bb.Accelerator, mygo.GlobalShortcutOptions{
			Description: bb.Description,
			OnKeys: func(keys string) {
				if keys == "" {
					setConflict("桌面未绑定（可能被拒绝或冲突）")
				}
			},
		}, func() {
			d.app.RunShortcutAction(bb.Action)
			d.svc.updater(func() {})
		})
		if err != nil {
			setConflict(strings.SplitN(err.Error(), "\n", 2)[0])
			log.Printf("全局快捷键 %s 注册失败: %v", bb.Accelerator, err)
		}
	}
}

// whenReady 在 MyGo App 就绪后建窗、注册快捷键、挂应用事件、建托盘。
func (d *desktop) whenReady() {
	// 主窗的创建收成一个闭包：首次创建与「退出被取消后重建」共用
	// 同一条路径，避免两套窗口选项漂移。
	d.newMainWindow = func() {
		w := mygo.NewWindow(mainWindowOptions(mygoui.View(appui.ShellView(d.app))))
		// 自绘的最大化按钮要跟着窗口状态换图标（最大化 ↔ 还原）。
		w.OnMaximize(func() { d.app.SetWindowMaximized(true) })
		w.OnUnmaximize(func() { d.app.SetWindowMaximized(false) })
		w.OnMinimize(func() { d.app.SetWindowMaximized(w.IsMaximized()) })
		// OnClose 是「关主窗」的唯一入口（关闭按钮、Ctrl+W、wmctrl 等
		// 都走它）：PreventDefault 即取消销毁，改隐藏到托盘。
		w.OnClose(func(e *mygo.CloseEvent) {
			if d.handleMainClose() {
				e.PreventDefault()
			}
		})
		wins.add(w)
		mainWin.Store(w)
		// 状态持久化可能把窗口恢复成最大化；同步一次按钮图标。
		d.app.SetWindowMaximized(w.IsMaximized())
	}
	d.newMainWindow()

	// 全局快捷键由 UI 的设置页决定：这里按当前偏好注册一次，之后设置变化
	// 通过 ShellDeps.ApplyGlobalShortcuts 回到这里重注册。
	d.app.ReapplyGlobalShortcuts()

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
		d.svc.p.Close()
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
	openDevWindows(d.toggleMini, d.toggleDesktopLyrics)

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
	tray.OnClick(d.showMain)
	tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{ID: "show", Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { d.showMain() }},
		{Type: mygo.MenuItemSeparator},
		{ID: "toggle", Label: "播放 / 暂停", Click: func(*mygo.MenuItem, *mygo.Window) {
			d.togglePlay()
			d.svc.updater(func() {})
		}},
		{ID: "prev", Label: "上一首", Click: func(*mygo.MenuItem, *mygo.Window) {
			d.prevTrack()
			d.svc.updater(func() {})
		}},
		{ID: "next", Label: "下一首", Click: func(*mygo.MenuItem, *mygo.Window) {
			d.nextTrack()
			d.svc.updater(func() {})
		}},
		{Type: mygo.MenuItemSeparator},
		{ID: "mini", Label: "迷你播放器", Click: func(*mygo.MenuItem, *mygo.Window) { d.toggleMini() }},
		{ID: "lyrics", Label: "桌面歌词", Click: func(*mygo.MenuItem, *mygo.Window) { d.toggleDesktopLyrics() }},
		{Type: mygo.MenuItemSeparator},
		{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { d.quit() }},
	}))
}
