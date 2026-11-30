package main

// 关闭主窗口的决策，独立成纯函数：不碰窗口、不读磁盘，方便单测。
//
// 语义（MyGo v0.10.0 window.go:924-936 `close()`）：
//   - OnClose 监听器里 `PreventDefault()` 即取消本次关闭，窗口保留；
//   - 不拦就是销毁窗口，销毁后 `mainWin` 指向已销毁对象，`Show()` 无效。
//
// 所以「隐藏到托盘」必须走 PreventDefault + Hide，不能靠 Close 后重建：
// 重建会换掉 `mygoui.View(appui.ShellView(app))` 挂载的窗口，UI 状态虽在
// Shell 里（页/队列/播放器都不随窗口走），但 StateKey 恢复、焦点、以及
// 迷你窗/歌词窗共享的 updater 都要重新接线，比拦截复杂且更易回归。

// closeAction 是关闭主窗口时要做的事。
type closeAction int

const (
	// closeToTray：隐藏主窗口，进程留在托盘继续跑（音乐不断）。
	closeToTray closeAction = iota
	// closeQuit：关闭即退出（设置里关掉了「关闭到托盘」）。
	closeQuit
)

// String 便于测试失败信息与日志可读。
func (a closeAction) String() string {
	switch a {
	case closeToTray:
		return "hide-to-tray"
	case closeQuit:
		return "quit"
	default:
		return "unknown"
	}
}

// decideClose 由「用户是否要求关闭到托盘」得出动作。
//
// 只做映射，不看窗口状态：托盘创建失败时调用方自己把偏好降级为 false
// （见 main.go 的 trayAvailable），否则会隐藏到一个不存在的托盘里，
// 用户再也找不回窗口。
func decideClose(closeToTrayPref bool) closeAction {
	if closeToTrayPref {
		return closeToTray
	}
	return closeQuit
}

// effectiveCloseToTray 把「用户偏好」与「托盘是否可用」合成为实际行为：
// 没有托盘就没有「留在托盘」这回事，一律按关闭即退出处理。
func effectiveCloseToTray(pref, trayAvailable bool) bool {
	return pref && trayAvailable
}
