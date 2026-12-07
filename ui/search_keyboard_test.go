package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// searchKeyboardShell 造一个联想已展开、输入框可聚焦的搜索页。
// search 回调通过 callbackQueue 在测试线程执行，避免和后台 goroutine 抢读。
func searchKeyboardShell(t *testing.T, words []string, search func(string)) (*Shell, *callbackQueue) {
	t.Helper()
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update: q.update,
		Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
			if search != nil {
				q.update(func() { search(keyword) })
			}
			return []domain.SearchSong{song("1", keyword)}, nil
		},
	})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴"
	s.suggestInput = "晴"
	s.suggestWords = words
	s.suggestState = stateLoaded
	return s, q
}

func focusSearchField(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("搜索关键词"); err != nil {
		t.Fatalf("聚焦搜索框失败: %v", err)
	}
	tt.Frame()
}

// ↓×2 高亮第二项，Enter 选中该项并搜索（等同于点击）。
func TestSearchSuggestKeyboardDownDownEnter(t *testing.T) {
	var got string
	s, q := searchKeyboardShell(t, []string{"晴天", "晴空", "晴朗"}, func(kw string) { got = kw })
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	focusSearchField(t, tt)

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !s.suggestNav || s.suggestHighlight != 0 {
		t.Fatalf("第一次 ↓ 应高亮第一项：nav=%v highlight=%d", s.suggestNav, s.suggestHighlight)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if s.suggestHighlight != 1 {
		t.Fatalf("第二次 ↓ 应高亮第二项，实际 %d", s.suggestHighlight)
	}

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	q.wait(t, 1)
	if got != "晴空" {
		t.Fatalf("Enter 应搜索高亮项「晴空」，实际 %q", got)
	}
	if s.query != "晴空" || s.searchKeyword != "晴空" || !s.searchCommitted {
		t.Fatalf("选中后状态不对：query=%q keyword=%q committed=%v", s.query, s.searchKeyword, s.searchCommitted)
	}
}

// 没有高亮时 Enter 仍直接搜索输入内容，不选第一条联想。
func TestSearchSuggestEnterWithoutHighlightSearchesInput(t *testing.T) {
	var got string
	s, q := searchKeyboardShell(t, []string{"晴天", "晴空"}, func(kw string) { got = kw })
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	focusSearchField(t, tt)

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	q.wait(t, 1)
	if got != "晴" {
		t.Fatalf("无高亮时 Enter 应搜索输入「晴」，实际 %q", got)
	}
	if s.suggestNav {
		t.Fatal("直接搜索不应留下键盘高亮")
	}
}

// Esc 收起联想列表并保留输入内容。
func TestSearchSuggestEscClosesKeepsInput(t *testing.T) {
	s, _ := searchKeyboardShell(t, []string{"晴天", "晴空"}, nil)
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	focusSearchField(t, tt)
	tt.Key(0, ui.KeyDown)
	tt.Frame()

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !s.suggestClosed || s.suggestNav {
		t.Fatalf("Esc 后应收起列表并清高亮：closed=%v nav=%v", s.suggestClosed, s.suggestNav)
	}
	if s.query != "晴" {
		t.Fatalf("Esc 不应清空输入，query=%q", s.query)
	}
	if tt.HasText("↑↓ 选择 · Enter 搜索 · Esc 收起") {
		t.Fatal("Esc 后联想列表应已收起")
	}
}

// 中文输入法组合期间方向键属于输入法：不得移动联想高亮。
func TestSearchSuggestKeysIgnoredWhileComposing(t *testing.T) {
	s, _ := searchKeyboardShell(t, []string{"晴天", "晴空", "晴朗"}, nil)
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	focusSearchField(t, tt)

	tt.Compose("qing", 4)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()

	if s.suggestNav || s.suggestHighlight != 0 {
		t.Fatalf("组合输入中方向键不应移动高亮：nav=%v highlight=%d", s.suggestNav, s.suggestHighlight)
	}
	// Enter 在组合期间也不应触发搜索。
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.searchCommitted {
		t.Fatal("组合输入中 Enter 不应提交搜索")
	}
}

// 高亮下移到列表可视区外时，列表跟着滚动把该项露出来。
func TestSearchSuggestHighlightScrollsIntoView(t *testing.T) {
	words := make([]string, 0, 12)
	for _, w := range []string{"晴1", "晴2", "晴3", "晴4", "晴5", "晴6", "晴7", "晴8", "晴9", "晴10", "晴11", "晴12"} {
		words = append(words, w)
	}
	s, _ := searchKeyboardShell(t, words, nil)
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	focusSearchField(t, tt)
	for range 12 {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if s.suggestHighlight != 11 {
		t.Fatalf("连续 ↓ 应停在最后一项，实际 %d", s.suggestHighlight)
	}
	if !tt.HasText("晴12") {
		t.Fatalf("高亮最后一项后应滚动到可见；已渲染：%v", tt.Texts())
	}
}

// 侧栏全局搜索的联想列表也要能用键盘选：↓×2 高亮第二项，Enter 搜索该项。
func TestSidebarSearchSuggestKeyboardDownDownEnter(t *testing.T) {
	var got string
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update: q.update,
		Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
			q.update(func() { got = keyword })
			return []domain.SearchSong{song("1", keyword)}, nil
		},
	})
	s.page = pageHome
	s.searchStarted = true
	s.query = "晴"
	s.suggestInput = "晴"
	s.suggestWords = []string{"晴天", "晴空", "晴朗"}
	s.suggestState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("全局搜索"); err != nil {
		t.Fatalf("聚焦侧栏搜索框失败: %v", err)
	}
	tt.Frame()

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !s.suggestNav || s.suggestHighlight != 1 {
		t.Fatalf("侧栏两次 ↓ 应高亮第二项：nav=%v highlight=%d", s.suggestNav, s.suggestHighlight)
	}

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	q.wait(t, 1)
	if got != "晴空" {
		t.Fatalf("侧栏 Enter 应搜索高亮项「晴空」，实际 %q", got)
	}
	if s.page != pageSearch || s.searchKeyword != "晴空" {
		t.Fatalf("侧栏选中后 page=%v keyword=%q", s.page, s.searchKeyword)
	}
}

// 侧栏输入框组合输入中，方向键与 Enter 同样不触发联想导航。
func TestSidebarSearchSuggestKeysIgnoredWhileComposing(t *testing.T) {
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{Update: q.update})
	s.page = pageHome
	s.searchStarted = true
	s.query = "晴"
	s.suggestInput = "晴"
	s.suggestWords = []string{"晴天", "晴空", "晴朗"}
	s.suggestState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("全局搜索"); err != nil {
		t.Fatalf("聚焦侧栏搜索框失败: %v", err)
	}
	tt.Frame()

	tt.Compose("qing", 4)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.suggestNav || s.searchCommitted {
		t.Fatalf("侧栏组合输入中不应导航或提交：nav=%v committed=%v", s.suggestNav, s.searchCommitted)
	}
}
