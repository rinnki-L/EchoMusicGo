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
	{ui.Ctrl, ui.KeyM, shortcutCyclePlayMode, "Ctrl+M"},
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
	case shortcutQuit:
		return "退出应用"
	}
	return ""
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
	case shortcutQuit:
		if s.deps.Quit != nil {
			s.deps.Quit()
		}
	}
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
