package ui

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// 输入变化会收起上一次的结果：旧列表不再对应当前输入。
func TestEditingQueryClearsPreviousResults(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	gen := s.beginSearch("晴天")
	s.applySearch(gen, []domain.SearchSong{song("1", "晴天")}, nil)
	if s.searchState != stateLoaded {
		t.Fatalf("前置状态未就绪：%v", s.searchState)
	}

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	// 搜索结果行现在是「标题 + 独立可点的歌手/专辑名」多个文本节点，
	// 不再是一条拼接字符串；按标题判定结果是否渲染。
	if !tt.HasText("晴天") {
		t.Fatalf("结果未渲染：%v", tt.Texts())
	}

	// 继续输入：结果收起，回到联想态。
	s.query = "晴天 live"
	tt.Frame()
	if s.searchState != stateIdle || len(s.results) != 0 {
		t.Fatalf("输入变化后应收起结果：state=%v results=%d", s.searchState, len(s.results))
	}
	if tt.HasText("晴天") {
		t.Fatal("旧结果行仍然可见")
	}
	if s.suggestState != stateLoading {
		t.Fatalf("应进入联想加载态，state=%v", s.suggestState)
	}
}

// 清空输入后回到热搜/历史，不残留联想或结果。
func TestClearingQueryReturnsToHotAndHistory(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.searchStarted = true
	s.hotGroups = hotGroupsForTest()
	s.hotState = stateLoaded
	s.history = []string{"旧搜索"}
	s.historyState = stateLoaded
	s.query = "晴"
	s.suggestInput = "晴"
	s.suggestWords = []string{"晴天 live"}
	s.suggestState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("晴天 live") {
		t.Fatalf("联想未渲染：%v", tt.Texts())
	}

	s.query = ""
	tt.Frame()
	if s.suggestState != stateIdle || len(s.suggestWords) != 0 {
		t.Fatalf("清空后联想应复位：state=%v words=%v", s.suggestState, s.suggestWords)
	}
	if !tt.HasText("周杰伦") || !tt.HasText("旧搜索") {
		t.Fatalf("清空后应回到热搜/历史：%v", tt.Texts())
	}
}

// 点击热搜发起搜索时，不应再为同一关键词排队一次联想请求。
func TestClickHotDoesNotQueueSuggest(t *testing.T) {
	q := newCallbackQueue()
	suggestCalls := make(chan string, 4)
	s := newTestShell(ShellDeps{
		Update: q.update,
		HotSearches: func(ctx context.Context) ([]domain.HotSearchGroup, error) {
			return hotGroupsForTest(), nil
		},
		LoadSearchHistory: func() ([]string, error) { return nil, nil },
		Suggest: func(ctx context.Context, keyword string) ([]string, error) {
			suggestCalls <- keyword
			return nil, nil
		},
		Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
			return []domain.SearchSong{song("1", keyword)}, nil
		},
	})
	s.page = pageSearch

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	q.wait(t, 2)
	tt.Frame()

	if err := tt.Click("周杰伦"); err != nil {
		t.Fatalf("点击热搜失败: %v", err)
	}
	q.wait(t, 1) // 搜索回调
	tt.Frame()
	// 推进足够久：若还残留防抖，这里会冒出联想请求。
	tt.Advance(time.Second)
	q.drain()
	tt.Frame()

	if n := len(suggestCalls); n != 0 {
		t.Fatalf("点击热搜后不应再发联想请求，实际 %d 次", n)
	}
	if s.searchState != stateLoaded {
		t.Fatalf("搜索未完成：state=%v", s.searchState)
	}
}
