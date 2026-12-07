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
func searchInputField(c *ui.Context, value *string, placeholder, label string) (ui.Element, ui.Element) {
	t := c.Theme()
	var in ui.Element
	row := ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(6, 10).
		Radius(ControlRadius).Background(t.Surface).Cursor(ui.CursorText)
	row.Children(func() {
		ui.Icon(c, iconSearch).Size(15, 15).TextColor(t.TextMuted)
		in = ui.TextInputBase(c, value).Grow(1).MinWidth(60).
			Placeholder(placeholder).Label(label)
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

// moveSuggest 在联想列表里移动高亮：没有高亮时 ↓ 落到第一项、↑ 落到
// 最后一项；已有高亮时上下夹在列表两端，与命令面板一样不循环。
func (s *Shell) moveSuggest(delta int) {
	words := s.visibleSuggestions()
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
	s.suggestList.ScrollIntoView(s.suggestHighlight)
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
