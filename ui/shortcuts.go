package ui

// 快捷键：窗口键、全局键与录制。
//
// 窗口键通过 c.OnWindowShortcut 注册；全局键由 main 调 MyGo GlobalShortcut
// 注册，设置页只保存加速器并通知 main 重注册。输入框聚焦时一律让路，
// 避免抢字符。录制时暂停窗口键注册，用 KeysDown/Modifiers 捕获组合。
//
// 映射抽成纯函数 shortcutActionFor，便于表驱动测试：MyGo 的 Tester 也能
// 发按键，但那只能证明「注册生效」，映射本身用纯函数钉住更直接。

import (
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type shortcutAction int

const (
	shortcutNone shortcutAction = iota
	shortcutTogglePlay
	shortcutSeekBack
	shortcutSeekForward
	shortcutPrev
	shortcutNext
	shortcutToggleLyrics
	shortcutOpenSettings
	shortcutQuit
	shortcutCyclePlayMode
	shortcutCommandPalette
	shortcutVolumeUp
	shortcutVolumeDown
	shortcutToggleNowPlaying
	shortcutToggleMini
	shortcutToggleDesktopLyrics
	shortcutLockDesktopLyrics
	shortcutShowMain
)

const shortcutSeekStep = 5 * time.Second

// shortcutBindings 是窗口快捷键的唯一来源：注册与纯函数映射都读它，
// 避免两处列表漂移。label 仅用于界面展示。
var shortcutBindings = []struct {
	mods   ui.Modifiers
	key    ui.Key
	action shortcutAction
	label  string
}{
	{0, ui.KeySpace, shortcutTogglePlay, "空格"},
	{0, ui.KeyLeft, shortcutSeekBack, "←"},
	{0, ui.KeyRight, shortcutSeekForward, "→"},
	{ui.Ctrl, ui.KeyLeft, shortcutPrev, "Ctrl+←"},
	{ui.Ctrl, ui.KeyRight, shortcutNext, "Ctrl+→"},
	{ui.Ctrl, ui.KeyL, shortcutToggleLyrics, "Ctrl+L"},
	{ui.Ctrl, ui.KeyP, shortcutToggleNowPlaying, "Ctrl+P"},
	{ui.Ctrl, ui.KeyM, shortcutCyclePlayMode, "Ctrl+M"},
	{ui.Ctrl, ui.KeyUp, shortcutVolumeUp, "Ctrl+↑"},
	{ui.Ctrl, ui.KeyDown, shortcutVolumeDown, "Ctrl+↓"},
	{ui.Ctrl, ui.Key1, shortcutToggleMini, "Ctrl+1"},
	{ui.Ctrl, ui.Key2, shortcutToggleDesktopLyrics, "Ctrl+2"},
	{0, ui.KeyUnknown, shortcutLockDesktopLyrics, ""},
	{ui.Ctrl, ui.KeyComma, shortcutOpenSettings, "Ctrl+,"},
	{ui.Ctrl, ui.KeyK, shortcutCommandPalette, "Ctrl+K"},
	{ui.Ctrl, ui.KeyQ, shortcutQuit, "Ctrl+Q"},
	{0, ui.KeyUnknown, shortcutShowMain, ""},
}

// ShortcutInfo 是一条全局（系统级）快捷键的展示信息；Conflict 非空表示未绑定/冲突。
type ShortcutInfo struct {
	Accelerator string
	Description string
	Conflict    string
}

// shortcutChoice 是一个可选按键。
type shortcutChoice struct {
	mods  ui.Modifiers
	key   ui.Key
	label string
}

// shortcutChoices 是每个动作可选的按键（第一项是默认值）。窗口内快捷键的
// 「自定义」就在这些预设里切换，避免自由捕获按键与输入法/系统冲突。
var shortcutChoices = map[shortcutAction][]shortcutChoice{
	shortcutTogglePlay:       {{0, ui.KeySpace, "空格"}, {ui.Ctrl, ui.KeySpace, "Ctrl+空格"}},
	shortcutSeekBack:         {{0, ui.KeyLeft, "←"}, {0, ui.KeyJ, "J"}},
	shortcutSeekForward:      {{0, ui.KeyRight, "→"}, {0, ui.KeyL, "L"}},
	shortcutPrev:             {{ui.Ctrl, ui.KeyLeft, "Ctrl+←"}, {ui.Ctrl, ui.KeyB, "Ctrl+B"}},
	shortcutNext:             {{ui.Ctrl, ui.KeyRight, "Ctrl+→"}, {ui.Ctrl, ui.KeyN, "Ctrl+N"}},
	shortcutToggleLyrics:     {{ui.Ctrl, ui.KeyL, "Ctrl+L"}, {ui.Ctrl, ui.KeySlash, "Ctrl+/"}},
	shortcutToggleNowPlaying: {{ui.Ctrl, ui.KeyP, "Ctrl+P"}, {ui.Ctrl, ui.KeyEnter, "Ctrl+Enter"}},
	shortcutVolumeUp:         {{ui.Ctrl, ui.KeyUp, "Ctrl+↑"}},
	shortcutVolumeDown:       {{ui.Ctrl, ui.KeyDown, "Ctrl+↓"}},
	shortcutOpenSettings:     {{ui.Ctrl, ui.KeyComma, "Ctrl+,"}, {ui.Ctrl, ui.KeyS, "Ctrl+S"}},
	shortcutCyclePlayMode:    {{ui.Ctrl, ui.KeyM, "Ctrl+M"}, {ui.Ctrl, ui.KeyO, "Ctrl+O"}},
	shortcutCommandPalette:   {{ui.Ctrl, ui.KeyK, "Ctrl+K"}, {ui.Ctrl, ui.KeyJ, "Ctrl+J"}},
	shortcutQuit:             {{ui.Ctrl, ui.KeyQ, "Ctrl+Q"}, {ui.Ctrl, ui.KeyW, "Ctrl+W"}},
}

// shortcutActionName 返回动作的稳定键（持久化用），与枚举值解耦。
func shortcutActionName(a shortcutAction) string {
	switch a {
	case shortcutTogglePlay:
		return "toggle_play"
	case shortcutSeekBack:
		return "seek_back"
	case shortcutSeekForward:
		return "seek_forward"
	case shortcutPrev:
		return "prev"
	case shortcutNext:
		return "next"
	case shortcutToggleLyrics:
		return "toggle_lyrics"
	case shortcutOpenSettings:
		return "open_settings"
	case shortcutCyclePlayMode:
		return "cycle_play_mode"
	case shortcutCommandPalette:
		return "command_palette"
	case shortcutVolumeUp:
		return "volume_up"
	case shortcutVolumeDown:
		return "volume_down"
	case shortcutToggleNowPlaying:
		return "toggle_now_playing"
	case shortcutToggleMini:
		return "toggle_mini"
	case shortcutToggleDesktopLyrics:
		return "toggle_desktop_lyrics"
	case shortcutLockDesktopLyrics:
		return "lock_desktop_lyrics"
	case shortcutShowMain:
		return "show_main"
	case shortcutQuit:
		return "quit"
	}
	return ""
}

// applyShortcutOverrides 把持久化的「动作→按键标签」应用到默认绑定；找不到
// 对应选项的忽略，保持默认。
func applyShortcutOverrides(overrides map[string]string) {
	if len(overrides) == 0 {
		return
	}
	for i := range shortcutBindings {
		name := shortcutActionName(shortcutBindings[i].action)
		raw, ok := overrides[name]
		if !ok {
			continue
		}
		if mods, key, ok := decodeBinding(raw); ok {
			shortcutBindings[i].mods = mods
			shortcutBindings[i].key = key
			shortcutBindings[i].label = shortcutLabel(mods, key)
			continue
		}
		// 旧版本保存的是标签：按候选表找回。
		for _, ch := range shortcutChoices[shortcutBindings[i].action] {
			if ch.label == raw {
				shortcutBindings[i].mods = ch.mods
				shortcutBindings[i].key = ch.key
				shortcutBindings[i].label = ch.label
				break
			}
		}
	}
}

// shortcutOverrideMap 把当前绑定收成「动作→按键标签」，用于持久化。
func shortcutOverrideMap() map[string]string {
	out := make(map[string]string, len(shortcutBindings))
	for _, b := range shortcutBindings {
		if name := shortcutActionName(b.action); name != "" {
			out[name] = encodeBinding(b.mods, b.key)
		}
	}
	return out
}

// resetShortcutBindings 把所有窗口快捷键恢复到 shortcutChoices 的第一项（默认值）。
func resetShortcutBindings() {
	for i := range shortcutBindings {
		choices := shortcutChoices[shortcutBindings[i].action]
		if len(choices) == 0 {
			continue
		}
		def := choices[0]
		shortcutBindings[i].mods = def.mods
		shortcutBindings[i].key = def.key
		shortcutBindings[i].label = def.label
	}
}

// setShortcutBinding 把第 idx 条窗口快捷键改为 ch，并返回最新覆盖表。
func setShortcutBinding(idx int, ch shortcutChoice) map[string]string {
	if idx < 0 || idx >= len(shortcutBindings) {
		return shortcutOverrideMap()
	}
	shortcutBindings[idx].mods = ch.mods
	shortcutBindings[idx].key = ch.key
	shortcutBindings[idx].label = ch.label
	return shortcutOverrideMap()
}

// shortcutActionLabel 把动作翻成中文说明（设置页快捷键列表用）。
func shortcutActionLabel(a shortcutAction) string {
	switch a {
	case shortcutTogglePlay:
		return "播放 / 暂停"
	case shortcutSeekBack:
		return "后退 5 秒"
	case shortcutSeekForward:
		return "前进 5 秒"
	case shortcutPrev:
		return "上一首"
	case shortcutNext:
		return "下一首"
	case shortcutToggleLyrics:
		return "歌词面板开关"
	case shortcutOpenSettings:
		return "打开设置"
	case shortcutCyclePlayMode:
		return "切换播放模式"
	case shortcutCommandPalette:
		return "命令面板"
	case shortcutVolumeUp:
		return "音量增大"
	case shortcutVolumeDown:
		return "音量减小"
	case shortcutToggleNowPlaying:
		return "打开/关闭播放页"
	case shortcutToggleMini:
		return "打开/关闭迷你播放器"
	case shortcutToggleDesktopLyrics:
		return "打开/关闭桌面歌词"
	case shortcutLockDesktopLyrics:
		return "锁定/解锁桌面歌词"
	case shortcutShowMain:
		return "显示主界面"
	case shortcutQuit:
		return "退出应用"
	}
	return ""
}

// shortcutAvailable 报告动作在本次接线里是否可执行：窗口类动作没接线时
// 不在设置页列出，避免出现按了没反应的入口。
func (s *Shell) shortcutAvailable(a shortcutAction) bool {
	switch a {
	case shortcutToggleMini:
		return s.deps.ToggleMini != nil
	case shortcutToggleDesktopLyrics:
		return s.deps.ToggleDesktopLyrics != nil
	case shortcutLockDesktopLyrics:
		return s.deps.SetDesktopLyricLock != nil
	}
	return true
}

// shortcutActionFor 把修饰键+按键映射为动作。只接受表里登记的组合；
// 带 Shift/Alt 的组合不占用，留给输入法/系统。
func shortcutActionFor(mods ui.Modifiers, key ui.Key) shortcutAction {
	for _, b := range shortcutBindings {
		if b.key != ui.KeyUnknown && b.mods == mods && b.key == key {
			return b.action
		}
	}
	return shortcutNone
}

// defaultGlobalShortcutMap 是全局快捷键的默认值（动作名 → MyGo 加速器）。
// 其余动作默认没有全局键，用户可自行录制；显示主界面沿用旧默认。
func defaultGlobalShortcutMap() map[string]string {
	return map[string]string{
		"toggle_play":         "CmdOrCtrl+Shift+Space",
		"prev":                "CmdOrCtrl+Shift+Left",
		"next":                "CmdOrCtrl+Shift+Right",
		"show_main":           "CmdOrCtrl+Shift+M",
		"lock_desktop_lyrics": "CmdOrCtrl+Alt+L",
	}
}

// GlobalShortcutBinding 是交给 main 注册的一条全局快捷键。
type GlobalShortcutBinding struct {
	Action      string
	Accelerator string
	Description string
}

// GlobalShortcutBindings 导出给 main 注册；空加速器的不下发。
func (s *Shell) GlobalShortcutBindings() []GlobalShortcutBinding { return s.globalShortcutBindings() }

// ReapplyGlobalShortcuts 让 main 按当前设置重新注册（启动完成后调用）。
func (s *Shell) ReapplyGlobalShortcuts() { s.applyGlobalShortcuts() }

// RunShortcutAction 供 main 在全局快捷键回调里执行动作；返回是否找到。
func (s *Shell) RunShortcutAction(name string) bool {
	for _, b := range shortcutBindings {
		if shortcutActionName(b.action) == name {
			s.performShortcut(b.action)
			s.refresh()
			return true
		}
	}
	return false
}

// globalShortcutBindings 汇总当前全局快捷键（空加速器的不下发给 main）。
func (s *Shell) globalShortcutBindings() []GlobalShortcutBinding {
	out := make([]GlobalShortcutBinding, 0, len(shortcutBindings))
	for _, b := range shortcutBindings {
		name := shortcutActionName(b.action)
		if name == "" {
			continue
		}
		acc := strings.TrimSpace(s.globalShortcuts[name])
		if acc == "" {
			continue
		}
		out = append(out, GlobalShortcutBinding{
			Action:      name,
			Accelerator: acc,
			Description: shortcutActionLabel(b.action),
		})
	}
	return out
}

// applyGlobalShortcuts 把当前开关与绑定交给 main 重新注册，并落盘。
func (s *Shell) applyGlobalShortcuts() {
	if save := s.deps.SaveGlobalShortcuts; save != nil {
		if err := save(s.globalShortcutsEnabled, s.globalShortcuts); err != nil {
			log.Printf("ui: 保存全局快捷键失败: %v", err)
			s.notice = "保存全局快捷键失败：" + s.briefReason(err)
		}
	}
	if apply := s.deps.ApplyGlobalShortcuts; apply != nil {
		apply(s.globalShortcutsEnabled, s.globalShortcuts)
	}
	s.refresh()
}

// shortcutGlobal 返回动作当前的全局加速器。
func (s *Shell) shortcutGlobal(a shortcutAction) string {
	return s.globalShortcuts[shortcutActionName(a)]
}

// setGlobalShortcut 设置/清空一条全局快捷键并立即应用。
func (s *Shell) setGlobalShortcut(a shortcutAction, accelerator string) {
	name := shortcutActionName(a)
	if name == "" {
		return
	}
	if s.globalShortcuts == nil {
		s.globalShortcuts = map[string]string{}
	}
	if accelerator == "" {
		if name == "lock_desktop_lyrics" {
			// 这个动作是本次版本新增的：存空串而不是删键，明确表示
			// 「用户清空了它」，下次启动的默认值补链不会又注册回来。
			s.globalShortcuts[name] = ""
		} else {
			// 其余动作沿用既有语义：清空即从映射里移除。
			delete(s.globalShortcuts, name)
		}
	} else {
		s.globalShortcuts[name] = accelerator
	}
	s.applyGlobalShortcuts()
}

// setShortcutBindingAction 把动作的窗口按键改为 mods+key；key 为 KeyUnknown
// 表示清空。返回是否需要刷新界面。
func (s *Shell) setShortcutBindingAction(a shortcutAction, mods ui.Modifiers, key ui.Key) {
	if key != ui.KeyUnknown {
		for _, other := range shortcutBindings {
			if other.action != a && other.key == key && other.mods == mods {
				s.notice = "该按键已被「" + shortcutActionLabel(other.action) + "」使用"
				s.refresh()
				return
			}
		}
	}
	for i := range shortcutBindings {
		if shortcutBindings[i].action != a {
			continue
		}
		shortcutBindings[i].mods = mods
		shortcutBindings[i].key = key
		shortcutBindings[i].label = shortcutLabel(mods, key)
		s.saveShortcutOverrides(shortcutOverrideMap())
		s.refresh()
		return
	}
}

// startShortcutRecording 进入录制态；同一时刻只录一格。
func (s *Shell) startShortcutRecording(a shortcutAction, global bool) {
	s.shortcutRecording = a
	s.shortcutRecordingGlobal = global
	s.refresh()
}

func (s *Shell) stopShortcutRecording() {
	s.shortcutRecording = shortcutNone
	s.shortcutRecordingGlobal = false
	s.refresh()
}

// captureShortcut 每帧读取按住的键，录到一格就结束。Escape/Delete/Backspace
// 清空该格；可打印字符要求带 Ctrl/Alt/Super，避免把裸字母变成快捷键。
func (s *Shell) captureShortcut(c *ui.Context) {
	if s.shortcutRecording == shortcutNone {
		return
	}
	held := c.KeysDown()
	if len(held) == 0 {
		return
	}
	action := s.shortcutRecording
	global := s.shortcutRecordingGlobal
	mods := c.Modifiers()
	key := held[0]
	switch key {
	case ui.KeyEscape, ui.KeyDelete, ui.KeyBackspace:
		if global {
			s.setGlobalShortcut(action, "")
		} else {
			s.setShortcutBindingAction(action, 0, ui.KeyUnknown)
		}
		s.stopShortcutRecording()
		return
	case ui.KeyUnknown:
		return
	}
	if printableKey(key) && mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 {
		return // 裸字母/数字留给输入框与普通输入
	}
	if global {
		acc := shortcutAccelerator(mods, key)
		if acc == "" {
			s.notice = "这个按键不能用作全局快捷键"
			s.stopShortcutRecording()
			return
		}
		s.setGlobalShortcut(action, acc)
	} else {
		s.setShortcutBindingAction(action, mods, key)
	}
	s.stopShortcutRecording()
}

// registerShortcuts 每帧在根视图注册一次（MyGo 的动作表按帧重建）。
func (s *Shell) registerShortcuts(c *ui.Context) {
	if s.closePromptOpen {
		// 关窗询问打开时只响应 Esc：与「最小化到托盘」一样走安全选项。
		c.OnWindowShortcut(0, ui.KeyEscape, func() { s.chooseClose(true) })
		return
	}
	if s.shortcutRecording != shortcutNone {
		// 录制时不再触发任何快捷键，只把按键交给 captureShortcut。
		s.captureShortcut(c)
		return
	}
	for _, b := range shortcutBindings {
		if b.key == ui.KeyUnknown {
			continue
		}
		action := b.action
		c.OnWindowShortcut(b.mods, b.key, func() {
			if c.FocusTakesText() {
				return
			}
			s.performShortcut(action)
		})
	}
	if s.menu.open {
		c.OnWindowShortcut(0, ui.KeyEscape, func() { s.closeCloudyMenu() })
	}
	if s.npOpen {
		c.OnWindowShortcut(0, ui.KeyEscape, func() { s.closeNowPlaying() })
	}
	if s.cmdOpen {
		c.OnWindowShortcut(0, ui.KeyEscape, func() { s.closeCommandPalette() })
		c.OnWindowShortcut(0, ui.KeyUp, func() {
			if s.cmdSelected > 0 {
				s.cmdSelected--
			}
		})
		c.OnWindowShortcut(0, ui.KeyDown, func() {
			if s.cmdSelected < len(s.filteredCommands())-1 {
				s.cmdSelected++
			}
		})
	}
}

func (s *Shell) performShortcut(action shortcutAction) {
	switch action {
	case shortcutTogglePlay:
		s.togglePlay()
	case shortcutSeekBack:
		s.seekBy(-shortcutSeekStep)
	case shortcutSeekForward:
		s.seekBy(shortcutSeekStep)
	case shortcutPrev:
		s.prevSong()
	case shortcutNext:
		s.nextSong()
	case shortcutToggleLyrics:
		s.toggleLyrics()
	case shortcutOpenSettings:
		s.navigate(pageSettings)
	case shortcutCyclePlayMode:
		s.cyclePlayMode()
	case shortcutCommandPalette:
		if s.cmdOpen {
			s.closeCommandPalette()
		} else {
			s.openCommandPalette()
		}
	case shortcutVolumeUp:
		s.stepVolume(0.05)
	case shortcutVolumeDown:
		s.stepVolume(-0.05)
	case shortcutToggleNowPlaying:
		s.toggleNowPlaying()
	case shortcutToggleMini:
		if s.deps.ToggleMini != nil {
			s.deps.ToggleMini()
		}
	case shortcutToggleDesktopLyrics:
		if s.deps.ToggleDesktopLyrics != nil {
			s.deps.ToggleDesktopLyrics()
		}
	case shortcutLockDesktopLyrics:
		if s.deps.SetDesktopLyricLock != nil {
			s.setDesktopLyricLocked(!s.desktopLyricLocked)
		}
	case shortcutShowMain:
		if s.deps.ShowMain != nil {
			s.deps.ShowMain()
		}
	case shortcutQuit:
		if s.deps.Quit != nil {
			s.deps.Quit()
		}
	}
}

// EnsureGlobalShortcutDefault 在偏好里完全没有某个动作的键时补上默认值
// （用于本次版本新增的全局动作；用户保存过的映射不动）。
func (s *Shell) EnsureGlobalShortcutDefault(name, accelerator string) {
	if name == "" || accelerator == "" {
		return
	}
	if s.globalShortcuts == nil {
		s.globalShortcuts = map[string]string{}
	}
	if _, ok := s.globalShortcuts[name]; ok {
		return
	}
	s.globalShortcuts[name] = accelerator
	s.applyGlobalShortcuts()
}

// stepVolume 按步长调整音量并落盘，供音量快捷键与各处复用。
func (s *Shell) stepVolume(delta float64) {
	s.volume = clampUnit(s.volume + delta)
	if s.player != nil {
		s.player.SetVolume(s.volume)
	}
	s.saveVolume()
}

// seekBy 相对当前进度跳 delta，clamp 到 [0, Duration]；时长未知（0）时
// 只保证不为负。
func (s *Shell) seekBy(delta time.Duration) {
	if s.player == nil {
		return
	}
	pos := s.player.Position() + delta
	if pos < 0 {
		pos = 0
	}
	if dur := s.player.Duration(); dur > 0 && pos > dur {
		pos = dur
	}
	s.player.Seek(pos)
}
