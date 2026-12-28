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
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	mygoui "github.com/egoist/mygo/ui"

	"probe/services"
	"probe/store"
	appui "probe/ui"
)

// desktop 是窗口/托盘/生命周期的装配状态。
type desktop struct {
	svc *appServices

	app      *appui.Shell
	winMu    sync.Mutex
	miniWin  *mygo.Window
	lyricWin *mygo.Window
	// lyricUnlockWin 是仅非 Wayland 的 32×32 悬浮解锁把手；锁定且歌词窗可见时存在。
	lyricUnlockWin *mygo.Window
	// lyricPendingW/H 是最近一次缩放请求的目标尺寸；GTK configure 异步，
	// 松手落盘用它而不是当帧的窗口尺寸。
	lyricPendingW int
	lyricPendingH int
	newMainWindow func()
	// startHidden 表示本次由开机自启动拉起：托盘就绪后隐藏主窗。
	startHidden bool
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
			// 媒体键改动了播放/暂停/进度后立刻回写状态，让下一次切换基于真实状态。
			d.svc.syncMediaPlayback()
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
		x, y := 0, 0
		locked := false
		if prefs, err := store.LoadPreferences(d.svc.st); err == nil {
			if prefs.DesktopLyricWidth > 0 {
				w = prefs.DesktopLyricWidth
			}
			if prefs.DesktopLyricHeight > 0 {
				h = prefs.DesktopLyricHeight
			}
			if prefs.DesktopLyricX > 0 || prefs.DesktopLyricY > 0 {
				x, y = prefs.DesktopLyricX, prefs.DesktopLyricY
			}
			locked = prefs.DesktopLyricLocked
		}
		if x == 0 && y == 0 {
			x, y = placeWindow(w, h, anchorBottomCenter)
		}
		d.lyricWin = mygo.NewWindow(mygo.WindowOptions{
			Title:          "echo-music-go lyrics",
			Width:          w,
			Height:         h,
			MinWidth:       360,
			MinHeight:      96,
			UseContentSize: true,
			Frameless:      true,
			Transparent:    true,
			AlwaysOnTop:    true,
			SkipTaskbar:    true,
			X:              x, Y: y,
			DisableResize: true,
			// 锁定不再整窗 ignore：改由输入区域只留小锁，见
			// applyLyricLockLocked / setDesktopLyricLockHotspot。
			IgnoreMouseEvents: false,
			// 视图自带拖动区与关闭按钮，这里不再包一层。
			Content: mygoui.View(appui.DesktopLyricsView(d.app)),
		})
		wins.add(d.lyricWin)
		if locked {
			d.applyLyricLockLocked()
		}
	}
	if created {
		return
	}
	if d.lyricWin.IsVisible() {
		d.lyricWin.Hide()
		d.destroyLyricUnlockHandle()
		return
	}
	d.lyricWin.Show()
	// Wayland 下 keep-above 会被忽略，只有 gtk-layer-shell 的 overlay
	// 层能真正压在其他窗口上；没有该库时每次显示都再声明一次。
	d.lyricWin.SetAlwaysOnTop(true)
	// 重建/重显时重新应用锁定：窗口可能被销毁后重建，ignore 状态不随窗口走。
	d.applyLyricLockLocked()
}

// applyLyricLockLocked 把当前锁定状态重新应用到这个歌词窗（假定已持锁）。
func (d *desktop) applyLyricLockLocked() {
	prefs, err := store.LoadPreferences(d.svc.st)
	locked := false
	if err == nil {
		locked = prefs.DesktopLyricLocked
	}
	if d.lyricWin != nil && !d.lyricWin.IsDestroyed() {
		win := d.lyricWin
		win.Update(func() {
			win.SetInputRegion(nil)
			win.SetIgnoreMouseEvents(locked)
		})
	}
	if d.app != nil {
		d.app.SetDesktopLyricLockedState(locked)
	}
	if !locked {
		d.destroyLyricUnlockHandle()
	}
}

// setDesktopLyricLockHotspot 把锁定后的命中限制在小锁矩形；其余整窗穿透。
// 先 SetIgnoreMouseEvents(false)，因为 MyGo 里 ignore 会盖过输入区域。
func (d *desktop) setDesktopLyricLockHotspot(x, y, w, h int) {
	d.winMu.Lock()
	defer d.winMu.Unlock()
	if d.lyricWin == nil || d.lyricWin.IsDestroyed() || w <= 0 || h <= 0 {
		return
	}
	// SetInputRegion 在这类 Wayland layer 窗上实测不可靠：区域坐标看似
	// 正确，点击仍整窗穿透。退化成 Cloudy 的独立小窗：歌词窗整窗穿透，
	// 小窗画在锁定按钮原位，只有它接收鼠标。
	wx, wy := d.lyricWin.Position()
	cx := wx + x + w/2
	cy := wy + y + h/2
	const side = 44
	d.showLyricUnlockHandleAt(cx-side/2, cy-side/2, side, side)
}

// clearDesktopLyricLockHotspot 销毁小锁窗并恢复整窗命中（解锁后）。
func (d *desktop) clearDesktopLyricLockHotspot() {
	d.winMu.Lock()
	defer d.winMu.Unlock()
	if d.lyricWin != nil && !d.lyricWin.IsDestroyed() {
		win := d.lyricWin
		win.Update(func() {
			win.SetInputRegion(nil)
			win.SetIgnoreMouseEvents(false)
		})
	}
	d.destroyLyricUnlockHandle()
}

// setDesktopLyricLock 由 UI 的设置页/快捷键与托盘共用：落盘、应用穿透、
// 同步界面状态与托盘文案，并在非 Wayland 下建/销毁悬浮解锁把手。
func (d *desktop) setDesktopLyricLock(on bool) error {
	saveErr := d.svc.st.UpdatePreferences(func(prefs *store.Preferences) error {
		prefs.DesktopLyricLocked = on
		return nil
	})

	d.winMu.Lock()
	if d.lyricWin != nil && !d.lyricWin.IsDestroyed() {
		win := d.lyricWin
		win.Update(func() {
			win.SetInputRegion(nil)
			win.SetIgnoreMouseEvents(on)
		})
	}
	if !on {
		d.destroyLyricUnlockHandle()
	}
	d.winMu.Unlock()

	if d.app != nil {
		d.app.SetDesktopLyricLockedState(on)
	}
	d.refreshTrayMenu()
	return saveErr
}

// showLyricUnlockHandle 仅在非 Wayland 建 32×32 悬浮解锁把手（上游
// FloatingPlayerController 也是 !wayland() 才启用）；Wayland 分支直接不建。
// showLyricUnlockHandleAt 在屏幕坐标 x,y 放一枚 44×44 的小锁窗；锁定后
// 歌词窗整窗穿透，只有它接收鼠标，点它解锁。
func (d *desktop) showLyricUnlockHandleAt(x, y, w, h int) {
	if d.lyricWin == nil || d.lyricWin.IsDestroyed() || !d.lyricWin.IsVisible() {
		return
	}
	if d.lyricUnlockWin == nil {
		d.lyricUnlockWin = mygo.NewWindow(mygo.WindowOptions{
			Title:       "echo-music-go unlock lyrics",
			Width:       w,
			Height:      h,
			Frameless:   true,
			Transparent: true,
			AlwaysOnTop: true,
			SkipTaskbar: true,
			X:           x, Y: y,
			DisableResize: true,
			Content:       mygoui.View(appui.DesktopLyricLockHotspot(d.app)),
		})
		wins.add(d.lyricUnlockWin)
		return
	}
	if d.lyricUnlockWin.IsDestroyed() {
		d.lyricUnlockWin = nil
		d.showLyricUnlockHandleAt(x, y, w, h)
		return
	}
	d.lyricUnlockWin.SetAlwaysOnTop(true)
	d.lyricUnlockWin.SetPosition(x, y)
	d.lyricUnlockWin.SetSize(w, h)
}

func (d *desktop) destroyLyricUnlockHandle() {
	if d.lyricUnlockWin != nil {
		if !d.lyricUnlockWin.IsDestroyed() {
			d.lyricUnlockWin.Destroy()
		}
		d.lyricUnlockWin = nil
	}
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

// trimMemory 把 Go 运行时里已空闲的页还给系统。窗口藏到托盘或最小化时调用：
// 此刻没人看得见重绘，只回收空闲页，不丢任何缓存与播放状态。
func trimMemory() {
	debug.FreeOSMemory()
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
		trimMemory()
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
		trimMemory()
		return
	}
	d.quit()
}

// saveCloseChoice 记住首次关窗的选择，并同步设置页开关。
func (d *desktop) saveCloseChoice(toTray bool) {
	err := d.svc.st.UpdatePreferences(func(prefs *store.Preferences) error {
		prefs.CloseToTray = toTray
		prefs.CloseChoiceMade = true
		return nil
	})
	if err != nil {
		log.Printf("保存关窗选择失败: %v", err)
	}
	if d.app != nil {
		d.app.SetCloseToTray(toTray)
	}
}

// buildShell 装配 Shell（依赖 buildShellDeps 与服务层）。
func (d *desktop) buildShell() {
	d.app = appui.NewShell(buildShellDeps(d.svc, shellHandlers{
		toggleMini:               d.toggleMini,
		toggleDesktopLyrics:      d.toggleDesktopLyrics,
		showMain:                 d.showMain,
		quit:                     d.quit,
		applyGlobalShortcuts:     d.applyGlobalShortcuts,
		resizeDesktopLyrics:      d.resizeDesktopLyrics,
		closeChoice:              d.finishClosePrompt,
		desktopLyricPosition:     d.desktopLyricPosition,
		moveDesktopLyrics:        d.moveDesktopLyrics,
		saveDesktopLyricWindow:   d.saveDesktopLyricWindow,
		resetDesktopLyricWindow:  d.resetDesktopLyricWindow,
		setDesktopLyricLock:      d.setDesktopLyricLock,
		setDesktopLyricHotspot:   d.setDesktopLyricLockHotspot,
		clearDesktopLyricHotspot: d.clearDesktopLyricLockHotspot,
	}))
	// 本次版本新增的全局动作：旧偏好里没有这个键时补默认值（Ctrl+Alt+L）。
	d.app.EnsureGlobalShortcutDefault("lock_desktop_lyrics", "CmdOrCtrl+Alt+L")
	// 把持久化的窗口尺寸/位置与锁定状态同步给设置页与工具条。
	if prefs, err := store.LoadPreferences(d.svc.st); err == nil {
		d.app.SetDesktopLyricWindowSize(prefs.DesktopLyricWidth, prefs.DesktopLyricHeight)
		d.app.SetDesktopLyricLockedState(prefs.DesktopLyricLocked)
	}
}

// resizeDesktopLyrics 由 UI 缩放逐帧调用；记下目标尺寸，松手落盘用。
func (d *desktop) resizeDesktopLyrics(w, h int) {
	d.winMu.Lock()
	defer d.winMu.Unlock()
	d.lyricPendingW, d.lyricPendingH = w, h
	if d.lyricWin != nil && !d.lyricWin.IsDestroyed() {
		d.lyricWin.SetSize(w, h)
	}
}

// desktopLyricPosition 返回歌词窗左上角；无窗口时 0,0（无窗口测试视图）。
func (d *desktop) desktopLyricPosition() (int, int) {
	d.winMu.Lock()
	defer d.winMu.Unlock()
	if d.lyricWin == nil || d.lyricWin.IsDestroyed() {
		return 0, 0
	}
	return d.lyricWin.Position()
}

// moveDesktopLyrics 由左/上边缩放逐帧调用，同时改位置。
func (d *desktop) moveDesktopLyrics(x, y int) {
	d.winMu.Lock()
	defer d.winMu.Unlock()
	if d.lyricWin != nil && !d.lyricWin.IsDestroyed() {
		d.lyricWin.SetPosition(x, y)
	}
}

// saveDesktopLyricWindow 松手时落盘位置与尺寸；窗口自己报的最终值优先，
// 因为 GTK configure 在松手那一帧可能还没落地。
func (d *desktop) saveDesktopLyricWindow(x, y, w, h int) error {
	d.winMu.Lock()
	if d.lyricWin != nil && !d.lyricWin.IsDestroyed() {
		if ax, ay := d.lyricWin.Position(); ax != 0 || ay != 0 {
			x, y = ax, ay
		}
		if aw, ah := d.lyricWin.Size(); aw > 0 && ah > 0 {
			w, h = aw, ah
		}
	}
	if d.lyricPendingW > 0 && d.lyricPendingH > 0 {
		w, h = d.lyricPendingW, d.lyricPendingH
	}
	d.lyricPendingW, d.lyricPendingH = 0, 0
	d.winMu.Unlock()
	return d.svc.st.UpdatePreferences(func(prefs *store.Preferences) error {
		prefs.DesktopLyricX = x
		prefs.DesktopLyricY = y
		prefs.DesktopLyricWidth = w
		prefs.DesktopLyricHeight = h
		return nil
	})
}

// resetDesktopLyricWindow 由设置页「重置」调用：回到 900×160 并底部居中。
// Wayland 的 layer 窗不接受程序化 resize（只有指针拖动时合成器才认），
// 所以落盘后用新尺寸重建这扇窗。
func (d *desktop) resetDesktopLyricWindow() (int, int) {
	w, h := lyricsWidth, lyricsHeight
	x, y := placeWindow(w, h, anchorBottomCenter)
	// 只重置窗口几何这四个字段，其它偏好（主题、音质、歌词样式等）原样保留：
	// 这是字段级更新，不是整份偏好重置。
	if err := d.svc.st.UpdatePreferences(func(prefs *store.Preferences) error {
		prefs.DesktopLyricX = x
		prefs.DesktopLyricY = y
		prefs.DesktopLyricWidth = w
		prefs.DesktopLyricHeight = h
		return nil
	}); err != nil {
		log.Printf("保存桌面歌词窗口位置失败: %v", err)
	}
	d.winMu.Lock()
	win := d.lyricWin
	d.winMu.Unlock()
	if win != nil && !win.IsDestroyed() {
		// 从浮窗自己的帧里不能立刻销毁它：交给下一帧的主线程回调。
		win.Update(func() { d.recreateLyricWindow() })
	}
	return w, h
}

// recreateLyricWindow 销毁并按当前偏好重建歌词窗（重置尺寸用）。
func (d *desktop) recreateLyricWindow() {
	d.winMu.Lock()
	win := d.lyricWin
	visible := win != nil && !win.IsDestroyed() && win.IsVisible()
	d.destroyLyricUnlockHandle()
	if win != nil && !win.IsDestroyed() {
		win.Destroy()
	}
	d.lyricWin = nil
	d.winMu.Unlock()
	if visible {
		d.toggleDesktopLyrics()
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
		w.OnMinimize(func() {
			d.app.SetWindowMaximized(w.IsMaximized())
			trimMemory()
		})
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

	// 上次退出时正在播放：窗口就绪后自动续播恢复出来的当前曲（上次是暂停
	// 则不自动开播，恢复后保持暂停等用户起播）。
	if d.svc.playback != nil && d.svc.playback.RestoreAutoPlay() {
		d.app.ResumeRestored()
	}

	// 全局快捷键由 UI 的设置页决定：这里按当前偏好注册一次，之后设置变化
	// 通过 ShellDeps.ApplyGlobalShortcuts 回到这里重注册。
	d.app.ReapplyGlobalShortcuts()

	// 后台检查完成或用户在更新窗里回答后，刷新设置页的「可用版本 / 上次
	// 检查 / 自动下载」；回调按插件约定跑在主线程，但窗口可能还没建好
	// （Tester/无窗口），仍走 wins.update 的统一入口。
	updater.OnChange(func() {
		d.svc.updater(func() { d.app.RefreshUpdateStatus() })
	})
	updater.OnInstalled(func() {
		log.Printf("更新已安装，重启后运行新版本")
	})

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
		// 退出前落一次最终播放现场：5 秒定时保存可能错过退出瞬间，
		// 尤其是「退出时是播还是停」，下次启动据此决定是否自动续播。
		d.svc.playback.SaveState()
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
	tray.SetMenu(mygo.NewMenu(d.trayMenu()))

	// 开机自启动：托盘已就绪，隐藏主窗在后台运行；托盘「显示主窗口」可召回。
	// 首次协议/登录过期等启动遮罩必须先让用户看到，不能被藏进托盘。
	// 托盘创建失败时也保持窗口可见，避免藏进一个不存在的地方。
	if d.startHidden {
		if d.app.StartupNeedsAttention() {
			log.Printf("开机自启动：启动遮罩待处理，保持主窗口可见")
		} else if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
			w.Hide()
			log.Printf("开机自启动：主窗口已隐藏到托盘")
		}
	}
}

// trayMenu 是托盘菜单；桌面歌词锁定项随状态改文案，装配点只此一处。
func (d *desktop) trayMenu() []*mygo.MenuItem {
	return []*mygo.MenuItem{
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
		{ID: "lyrics", Label: "打开/关闭桌面歌词", Click: func(*mygo.MenuItem, *mygo.Window) { d.toggleDesktopLyrics() }},
		{ID: "lyriclock", Label: d.lyricLockLabel(), Click: func(*mygo.MenuItem, *mygo.Window) { d.toggleLyricLock() }},
		{Type: mygo.MenuItemSeparator},
		{ID: "update", Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) { updater.CheckForUpdates() }},
		{Type: mygo.MenuItemSeparator},
		{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { d.quit() }},
	}
}

func (d *desktop) refreshTrayMenu() {
	if tray := trayPtr.Load(); tray != nil {
		tray.SetMenu(mygo.NewMenu(d.trayMenu()))
	}
}

func (d *desktop) lyricLockLabel() string {
	locked := false
	if prefs, err := store.LoadPreferences(d.svc.st); err == nil {
		locked = prefs.DesktopLyricLocked
	}
	return lyricLockMenuLabel(locked)
}

// lyricLockMenuLabel 是托盘项的文案：锁定态给「解锁」入口。
func lyricLockMenuLabel(locked bool) string {
	if locked {
		return "解锁桌面歌词"
	}
	return "锁定桌面歌词"
}

// lyricUnlockHandleAllowed 只在非 Wayland 建悬浮解锁把手：Wayland 下
// 应用不能定位/保持这扇小窗（上游 FloatingPlayerController 也 !wayland()）。
func (d *desktop) toggleLyricLock() {
	locked := false
	if prefs, err := store.LoadPreferences(d.svc.st); err == nil {
		locked = prefs.DesktopLyricLocked
	}
	if err := d.setDesktopLyricLock(!locked); err != nil {
		log.Printf("切换桌面歌词锁定失败: %v", err)
	}
}
