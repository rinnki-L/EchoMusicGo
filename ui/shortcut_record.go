package ui

// 快捷键录制：把窗口里按下的键组合转成可持久化的标签与全局加速器。
//
// 键位信息来自 Context.KeysDown/Modifiers：录制时每帧读取，拿到一个非
// 修饰键就收下并结束录制。可打印字符必须有 Ctrl/Alt/Super，避免把裸字母
// 注册成全局/窗口快捷键；F1–F12、方向键、媒体键等无修饰也允许。

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// keyDisplayName 返回按键在界面上的短名。
func keyDisplayName(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('A' + (key - ui.KeyA)))
	case key >= ui.Key0 && key <= ui.Key9:
		return strconv.Itoa(int(key - ui.Key0))
	}
	switch key {
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyEscape:
		return "Esc"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyTab:
		return "Tab"
	case ui.KeySpace:
		return "Space"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyInsert:
		return "Insert"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyLeft:
		return "←"
	case ui.KeyRight:
		return "→"
	case ui.KeyUp:
		return "↑"
	case ui.KeyDown:
		return "↓"
	case ui.KeyF1:
		return "F1"
	case ui.KeyF2:
		return "F2"
	case ui.KeyF3:
		return "F3"
	case ui.KeyF4:
		return "F4"
	case ui.KeyF5:
		return "F5"
	case ui.KeyF6:
		return "F6"
	case ui.KeyF7:
		return "F7"
	case ui.KeyF8:
		return "F8"
	case ui.KeyF9:
		return "F9"
	case ui.KeyF10:
		return "F10"
	case ui.KeyF11:
		return "F11"
	case ui.KeyF12:
		return "F12"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeyBackquote:
		return "`"
	}
	return ""
}

// acceleratorKey 返回 MyGo 全局加速器里的按键名；空串表示不支持。
func acceleratorKey(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('A' + (key - ui.KeyA)))
	case key >= ui.Key0 && key <= ui.Key9:
		return strconv.Itoa(int(key - ui.Key0))
	}
	switch key {
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyEscape:
		return "Escape"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyTab:
		return "Tab"
	case ui.KeySpace:
		return "Space"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyInsert:
		return "Insert"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyF1:
		return "F1"
	case ui.KeyF2:
		return "F2"
	case ui.KeyF3:
		return "F3"
	case ui.KeyF4:
		return "F4"
	case ui.KeyF5:
		return "F5"
	case ui.KeyF6:
		return "F6"
	case ui.KeyF7:
		return "F7"
	case ui.KeyF8:
		return "F8"
	case ui.KeyF9:
		return "F9"
	case ui.KeyF10:
		return "F10"
	case ui.KeyF11:
		return "F11"
	case ui.KeyF12:
		return "F12"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeyBackquote:
		return "`"
	}
	return ""
}

// modifiersLabel 把修饰键按固定顺序写成「Ctrl+Alt+Shift+Super」。
func modifiersLabel(mods ui.Modifiers) string {
	var parts []string
	if mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	return strings.Join(parts, "+")
}

// shortcutLabel 生成界面显示用的按键标签。
func shortcutLabel(mods ui.Modifiers, key ui.Key) string {
	if key == ui.KeyUnknown {
		return ""
	}
	name := keyDisplayName(key)
	if name == "" {
		name = fmt.Sprintf("Key%d", key)
	}
	if m := modifiersLabel(mods); m != "" {
		return m + "+" + name
	}
	return name
}

// shortcutAccelerator 生成 MyGo 全局快捷键字符串；不支持时返回空串。
func shortcutAccelerator(mods ui.Modifiers, key ui.Key) string {
	name := acceleratorKey(key)
	if name == "" {
		return ""
	}
	if m := modifiersLabel(mods); m != "" {
		return m + "+" + name
	}
	return name
}

// encodeBinding 把本地窗口快捷键编码成持久化字符串。
// 兼容旧版本直接保存标签的格式：解码时再按候选表查找。
func encodeBinding(mods ui.Modifiers, key ui.Key) string {
	if key == ui.KeyUnknown {
		return ""
	}
	return fmt.Sprintf("%d:%d", mods, key)
}

// decodeBinding 解析持久化字符串；旧标签交给调用方用候选表换算。
func decodeBinding(raw string) (mods ui.Modifiers, key ui.Key, ok bool) {
	parts := strings.SplitN(raw, ":", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	m, err := strconv.Atoi(parts[0])
	if err != nil || m < 0 || m > 255 {
		return 0, 0, false
	}
	k, err := strconv.Atoi(parts[1])
	if err != nil || k <= 0 || k > 65535 {
		return 0, 0, false
	}
	return ui.Modifiers(m), ui.Key(k), true
}

// printableKey 报告按键是否属于「需要修饰键才安全」的可打印字符。
func printableKey(key ui.Key) bool {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return true
	case key >= ui.Key0 && key <= ui.Key9:
		return true
	}
	switch key {
	case ui.KeySpace, ui.KeyMinus, ui.KeyEqual, ui.KeyComma, ui.KeyPeriod,
		ui.KeySlash, ui.KeySemicolon, ui.KeyQuote, ui.KeyBracketLeft,
		ui.KeyBracketRight, ui.KeyBackslash, ui.KeyBackquote:
		return true
	}
	return false
}
