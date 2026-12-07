package ui

// 搜索页的输入框与联想键盘导航。
//
// 输入框没有直接用 ui.SearchField：SearchField 自带 Esc 清空输入，
// 会与「Esc 只收起联想、保留输入」冲突。这里按 SearchField 同一套字段
// 尺寸（6/10 内距、8 圆角、Surface 底、hairline 边、聚焦转 accent）自绘，
// 换来一个可挂 Shortcut 的输入元素。方向键 / Enter / Esc 都挂在输入框
// 的焦点子树上，中文输入法组合期间 MyGo 会把按键交给输入法，不会触发
// 这些 shortcut（见 mygo compose_keys_test.go）。

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// searchInputField 画搜索页的搜索框，返回字段容器与真正的输入元素。
// 调用方用输入元素注册键盘动作（见 bindSearchKeyboard）。
//
// 结构对齐主界面/侧栏的 Cloudy 搜索字段：放大镜 + 输入框 + 行内清除（仅有
// 输入时出现）。清除交给 onClear，由调用方一并复位搜索/联想状态。
func searchInputField(c *ui.Context, value *string, placeholder, label string, onClear func()) (ui.Element, ui.Element) {
	t := c.Theme()
	var in ui.Element
	row := ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(6, 10).
		Radius(ControlRadius).Background(t.Surface).Cursor(ui.CursorText)
	row.Children(func() {
		ui.Icon(c, iconSearch).Size(15, 15).TextColor(t.TextMuted)
		in = ui.TextInputBase(c, value).Grow(1).MinWidth(60).
			Placeholder(placeholder).Label(label)
		if strings.TrimSpace(*value) != "" && onClear != nil {
			clear := ui.ButtonBase(c).Size(18, 18).Radius(999).
				Background(t.TextMuted.Alpha(0.4)).Label("清除")
			clear.Children(func() {
				ui.Icon(c, iconClose).Size(10, 10).TextColor(t.Surface)
			})
			if clear.Clicked() {
				onClear()
			}
		}
	})
	border := t.Border
	switch {
	case in.Focused():
		border = t.Accent
	case row.Hovered():
		border = t.Border.Mix(t.Text, 0.25)
	}
	row = row.Border(1, border).OnClick(func() { in.Focus() })
	return row, in
}

// bindSearchKeyboard 给搜索输入框挂上联想列表的键盘动作。
// 只在联想列表展开时注册，避免没有列表时抢走方向键。
func (s *Shell) bindSearchKeyboard(in ui.Element) {
	if !s.searchSuggestOpen() {
		if strings.TrimSpace(s.query) != "" {
			// 列表已收起时保留 SearchField 原本的 Esc 清空输入。
			in.OnShortcut(0, ui.KeyEscape, func() { s.clearSearchQuery() })
		}
		return
	}
	in.OnShortcut(0, ui.KeyDown, func() { s.moveSuggest(1) })
	in.OnShortcut(0, ui.KeyUp, func() { s.moveSuggest(-1) })
	in.OnShortcut(0, ui.KeyEscape, func() { s.dismissSuggestions() })
}

// bindSidebarSuggestKeyboard 给侧栏就地建议挂键盘动作。侧栏输入框仍是
// ui.SearchField（建在 shell_view，不归本文件改），所以这里注册窗口级
// shortcut：焦点在文本输入里才响应，避免抢走其它页面的方向键。
func (s *Shell) bindSidebarSuggestKeyboard(c *ui.Context) {
	if !s.sidebarSuggestOpen() {
		return
	}
	c.OnWindowShortcut(0, ui.KeyDown, func() {
		if c.FocusTakesText() {
			s.moveSuggestIn(s.sidebarSuggestionWords(), 1, false)
		}
	})
	c.OnWindowShortcut(0, ui.KeyUp, func() {
		if c.FocusTakesText() {
			s.moveSuggestIn(s.sidebarSuggestionWords(), -1, false)
		}
	})
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if c.FocusTakesText() {
			s.dismissSuggestions()
		}
	})
}

// searchSuggestOpen 报告联想列表此刻是否展开、可键盘选择。
func (s *Shell) searchSuggestOpen() bool {
	if s.searchCommitted || s.suggestClosed || strings.TrimSpace(s.query) == "" {
		return false
	}
	if s.suggestState != stateLoaded {
		return false
	}
	return len(s.visibleSuggestions()) > 0
}

// visibleSuggestions 是搜索页联想区实际展示的词（与渲染共用同一截断）。
func (s *Shell) visibleSuggestions() []string {
	words := s.mergedSuggestions(s.query)
	if len(words) > suggestWordsShown {
		words = words[:suggestWordsShown]
	}
	return words
}

// sidebarSuggestionWords 是侧栏就地建议实际展示的词（最多 8 条）。
func (s *Shell) sidebarSuggestionWords() []string {
	words := s.mergedSuggestions(s.query)
	if len(words) > 8 {
		words = words[:8]
	}
	return words
}

// sidebarSuggestOpen 报告侧栏就地建议是否展开、可键盘选择。
// 侧栏在输入为空/已提交/已 Esc 收起时都不渲染列表。
func (s *Shell) sidebarSuggestOpen() bool {
	if s.searchCommitted || s.suggestClosed || strings.TrimSpace(s.query) == "" {
		return false
	}
	return len(s.sidebarSuggestionWords()) > 0
}

// moveSuggest 在联想列表里移动高亮：没有高亮时 ↓ 落到第一项、↑ 落到
// 最后一项；已有高亮时上下夹在列表两端，与命令面板一样不循环。
func (s *Shell) moveSuggest(delta int) {
	s.moveSuggestIn(s.visibleSuggestions(), delta, true)
}

// moveSuggestIn 是搜索页与侧栏共用的高亮移动；scroll 只在搜索页的
// List 需要跟随滚动时打开。
func (s *Shell) moveSuggestIn(words []string, delta int, scroll bool) {
	if len(words) == 0 {
		s.resetSuggestNav(false)
		return
	}
	if !s.suggestNav {
		s.suggestNav = true
		if delta > 0 {
			s.suggestHighlight = 0
		} else {
			s.suggestHighlight = len(words) - 1
		}
	} else {
		next := s.suggestHighlight + delta
		next = max(0, min(next, len(words)-1))
		s.suggestHighlight = next
	}
	if scroll {
		s.suggestList.ScrollIntoView(s.suggestHighlight)
	}
}

// chooseHighlighted 在有高亮时选中它并返回 true；否则交给原来的直接搜索。
func (s *Shell) chooseHighlighted() bool {
	if !s.suggestNav {
		return false
	}
	words := s.visibleSuggestions()
	if s.suggestHighlight < 0 || s.suggestHighlight >= len(words) {
		return false
	}
	s.searchKeywordClicked(words[s.suggestHighlight])
	return true
}

// dismissSuggestions 收起联想列表并保留输入内容（Esc）。
func (s *Shell) dismissSuggestions() {
	s.suggestClosed = true
	s.resetSuggestNav(true)
}

// resetSuggestNav 清掉键盘高亮；resetList 同时把列表滚回顶部。
func (s *Shell) resetSuggestNav(resetList bool) {
	s.suggestNav = false
	s.suggestHighlight = -1
	if resetList {
		s.suggestList = ui.ListState{}
	}
}
