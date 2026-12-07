package ui

// 窗口级快捷键。只注册窗口快捷键（c.OnWindowShortcut），系统级/全局快捷键
// 由 main 负责；输入框聚焦时（c.FocusTakesText）一律让路，避免抢字符。
//
// 映射抽成纯函数 shortcutActionFor，便于表驱动测试：MyGo 的 Tester 也能
// 发按键，但那只能证明「注册生效」，映射本身用纯函数钉住更直接。

import (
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
	{ui.Ctrl, ui.KeyComma, shortcutOpenSettings, "Ctrl+,"},
	{ui.Ctrl, ui.KeyK, shortcutCommandPalette, "Ctrl+K"},
	{ui.Ctrl, ui.KeyQ, shortcutQuit, "Ctrl+Q"},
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
		label, ok := overrides[name]
		if !ok {
			continue
		}
		for _, ch := range shortcutChoices[shortcutBindings[i].action] {
			if ch.label == label {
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
			out[name] = b.label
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
	}
	return true
}

// shortcutActionFor 把修饰键+按键映射为动作。只接受表里登记的组合；
// 带 Shift/Alt 的组合不占用，留给输入法/系统。
func shortcutActionFor(mods ui.Modifiers, key ui.Key) shortcutAction {
	for _, b := range shortcutBindings {
		if b.mods == mods && b.key == key {
			return b.action
		}
	}
	return shortcutNone
}

// registerShortcuts 每帧在根视图注册一次（MyGo 的动作表按帧重建）。
func (s *Shell) registerShortcuts(c *ui.Context) {
	for _, b := range shortcutBindings {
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
	case shortcutQuit:
		if s.deps.Quit != nil {
			s.deps.Quit()
		}
	}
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
