package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// ---------------- 测试辅助 ----------------

// callbackQueue 把后台回调收进 channel，由测试线程执行：后台 goroutine
// 只做投递，不碰 Shell 字段，-race 下不会和帧构建竞争。
type callbackQueue struct {
	ch chan func()
}

func newCallbackQueue() *callbackQueue {
	return &callbackQueue{ch: make(chan func(), 32)}
}

func (q *callbackQueue) update(fn func()) { q.ch <- fn }

// drain 执行当前已排队的回调（不等待）。
func (q *callbackQueue) drain() int {
	n := 0
	for {
		select {
		case fn := <-q.ch:
			fn()
			n++
		default:
			return n
		}
	}
}

// wait 等 n 个回调并执行；超时即失败。
func (q *callbackQueue) wait(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case fn := <-q.ch:
			fn()
		case <-time.After(2 * time.Second):
			t.Fatalf("等待第 %d 次后台回调超时", i+1)
		}
	}
}

// waitUntil 持续消费回调，直到 cond() 为真或超时。用于「必须等到某个数据满足
// 条件」的场景：封面加载的失败回调 cc.update(func(){}) 也走同一 channel，
// wait(1) 可能先吞掉这些无关回调（TestSearchAlbumTabLoadMore 曾因此偶发
// rows 未追加）。这里按目标条件等待，避免依赖回调到达顺序。
func (q *callbackQueue) waitUntil(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.After(timeout)
	for !cond() {
		select {
		case fn := <-q.ch:
			fn()
		case <-deadline:
			t.Fatalf("等待回调条件超时（%s）", timeout)
		}
	}
}

// hotGroupsForTest 造两组热搜，关键词互不相同，便于点击定位。
func hotGroupsForTest() []domain.HotSearchGroup {
	return []domain.HotSearchGroup{
		{
			Title: "热搜榜",
			Keywords: []domain.HotKeyword{
				{Keyword: "周杰伦"}, {Keyword: "晴天"},
			},
		},
		{
			Title:    "新歌榜",
			Keywords: []domain.HotKeyword{{Keyword: "夜曲"}},
		},
	}
}

// ---------------- 热搜 / 历史加载与降级 ----------------

// 进入搜索页即加载热搜与历史，空输入时两块都渲染出来。
func TestSearchPageShowsHotGroupsAndHistory(t *testing.T) {
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update: q.update,
		HotSearches: func(ctx context.Context) ([]domain.HotSearchGroup, error) {
			return hotGroupsForTest(), nil
		},
		LoadSearchHistory: func() ([]string, error) {
			return []string{"旧搜索"}, nil
		},
	})
	s.page = pageSearch

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	q.wait(t, 2) // 热搜 + 历史各一次回调

	tt.Frame()
	for _, want := range []string{"热搜", "热搜榜", "周杰伦", "晴天", "搜索历史", "旧搜索"} {
		if !tt.HasText(want) {
			t.Fatalf("搜索页缺少 %q；已渲染：%v", want, tt.Texts())
		}
	}
	if s.hotState != stateLoaded || s.historyState != stateLoaded {
		t.Fatalf("状态：hot=%v history=%v", s.hotState, s.historyState)
	}
}

// 热搜接口失败只隐藏该区块并给一句提示，搜索框与历史照常可用。
func TestHotFailureDoesNotBlockSearch(t *testing.T) {
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update: q.update,
		HotSearches: func(ctx context.Context) ([]domain.HotSearchGroup, error) {
			return nil, errors.New("connection reset by peer\nstack trace")
		},
		LoadSearchHistory: func() ([]string, error) { return []string{"旧搜索"}, nil },
		Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
			return []domain.SearchSong{song("1", keyword)}, nil
		},
	})
	s.page = pageSearch

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	q.wait(t, 2)
	tt.Frame()

	if !tt.HasText("热搜暂时不可用") {
		t.Fatalf("热搜失败应只给一句提示；已渲染：%v", tt.Texts())
	}
	if strings.Contains(s.hotErr, "stack trace") {
		t.Fatalf("错误文案泄露堆栈: %q", s.hotErr)
	}
	if !tt.HasText("旧搜索") {
		t.Fatal("热搜失败不应连累搜索历史")
	}

	// 搜索照常可用。
	s.query = "晴天"
	tt.Frame()
	if err := tt.Click("搜索歌曲"); err != nil {
		t.Fatalf("点击搜索失败: %v", err)
	}
	q.wait(t, 1)
	tt.Frame()
	if s.searchState != stateLoaded {
		t.Fatalf("热搜失败后搜索应仍可用，state=%v status=%q", s.searchState, s.searchStatus)
	}
}

// 历史读取失败同样只影响自己的区块。
func TestHistoryFailureDegrades(t *testing.T) {
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update:            q.update,
		HotSearches:       func(ctx context.Context) ([]domain.HotSearchGroup, error) { return hotGroupsForTest(), nil },
		LoadSearchHistory: func() ([]string, error) { return nil, errors.New("bad file") },
	})
	s.page = pageSearch

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	q.wait(t, 2)
	tt.Frame()

	if s.historyState != stateError {
		t.Fatalf("historyState=%v", s.historyState)
	}
	if !tt.HasText("搜索历史暂时不可用") {
		t.Fatalf("历史失败未提示；已渲染：%v", tt.Texts())
	}
	if !tt.HasText("周杰伦") {
		t.Fatal("历史失败不应连累热搜")
	}
}

// 热搜为空（不是错误）时给可执行的空态文案，而不是「失败」。
func TestHotEmptyState(t *testing.T) {
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update:            q.update,
		HotSearches:       func(ctx context.Context) ([]domain.HotSearchGroup, error) { return nil, nil },
		LoadSearchHistory: func() ([]string, error) { return nil, nil },
	})
	s.page = pageSearch
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	q.wait(t, 2)
	tt.Frame()
	if s.hotState != stateEmpty || s.historyState != stateEmpty {
		t.Fatalf("hot=%v history=%v", s.hotState, s.historyState)
	}
	if !tt.HasText("热搜暂无内容") || !tt.HasText("还没有搜索历史") {
		t.Fatalf("空态文案未渲染：%v", tt.Texts())
	}
}

// ---------------- 联想防抖与作废 ----------------

// 输入后 250ms 内不发请求；期间继续输入会重置防抖，只有最后一次关键词真正
// 请求；旧关键词的迟到响应被丢弃。
func TestSuggestDebounceAndInvalidation(t *testing.T) {
	q := newCallbackQueue()
	calls := make(chan string, 8)
	s := newTestShell(ShellDeps{
		Update: q.update,
		Suggest: func(ctx context.Context, keyword string) ([]string, error) {
			calls <- keyword
			return []string{keyword + " live"}, nil
		},
	})
	s.page = pageSearch
	s.searchStarted = true

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	s.query = "晴"
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if got := len(calls); got != 0 {
		t.Fatalf("防抖期内不应请求，实际 %d 次", got)
	}

	// 继续输入：重置防抖。
	s.query = "晴天"
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if got := len(calls); got != 0 {
		t.Fatalf("重置防抖后 200ms 内不应请求，实际 %d 次", got)
	}

	// 越过截止时间：只发一次，关键词是最新的。
	tt.Advance(100 * time.Millisecond)
	select {
	case got := <-calls:
		if got != "晴天" {
			t.Fatalf("请求关键词 = %q, want 晴天", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("防抖到期后没有发起联想请求")
	}
	q.wait(t, 1)
	tt.Frame()
	if !tt.HasText("晴天 live") {
		t.Fatalf("联想词未渲染；已渲染：%v", tt.Texts())
	}
	if extra := len(calls); extra != 0 {
		t.Fatalf("防抖后只应请求一次，实际多出 %d 次", extra)
	}
}

// 旧 generation 的响应不落地。
func TestSuggestStaleResponseDiscarded(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch

	old := s.suggestGen
	s.suggestGen += 2 // 模拟期间输入又变了
	s.applySuggest(old, []string{"旧联想"}, nil)
	if len(s.suggestWords) != 0 || s.suggestState == stateLoaded {
		t.Fatalf("旧联想不应生效：state=%v words=%v", s.suggestState, s.suggestWords)
	}

	s.applySuggest(s.suggestGen, []string{"新联想"}, nil)
	if s.suggestState != stateLoaded || len(s.suggestWords) != 1 || s.suggestWords[0] != "新联想" {
		t.Fatalf("新联想未生效：state=%v words=%v", s.suggestState, s.suggestWords)
	}
}

// 联想失败只隐藏联想区并提示可直接回车搜索。
func TestSuggestFailureDegrades(t *testing.T) {
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update:  q.update,
		Suggest: func(ctx context.Context, keyword string) ([]string, error) { return nil, errors.New("timeout") },
	})
	s.page = pageSearch
	s.searchStarted = true

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	s.query = "晴天"
	tt.Frame()
	tt.Advance(suggestDebounce + 10*time.Millisecond)
	q.wait(t, 1)
	tt.Frame()

	if s.suggestState != stateError {
		t.Fatalf("suggestState=%v", s.suggestState)
	}
	if !tt.HasText("联想暂时不可用") || !tt.HasText("回车搜索") {
		t.Fatalf("联想失败文案未渲染：%v", tt.Texts())
	}
}

// ---------------- 点击热搜 / 历史 / 联想都发起搜索 ----------------

func TestClickHotHistoryAndSuggestSearch(t *testing.T) {
	cases := []struct {
		name  string
		label string
		setup func(s *Shell)
	}{
		{
			name:  "热搜",
			label: "周杰伦",
			setup: func(s *Shell) {
				s.hotGroups = hotGroupsForTest()
				s.hotState = stateLoaded
			},
		},
		{
			name:  "历史",
			label: "旧搜索",
			setup: func(s *Shell) {
				s.history = []string{"旧搜索"}
				s.historyState = stateLoaded
			},
		},
		{
			name:  "联想",
			label: "晴天 live",
			setup: func(s *Shell) {
				s.query = "晴"
				s.suggestInput = "晴"
				s.suggestWords = []string{"晴天 live"}
				s.suggestState = stateLoaded
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotKeyword string
			q := newCallbackQueue()
			s := newTestShell(ShellDeps{
				Update: q.update,
				Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
					gotKeyword = keyword
					return []domain.SearchSong{song("1", keyword)}, nil
				},
			})
			s.page = pageSearch
			s.searchStarted = true // 跳过热搜/历史加载，避免额外回调
			tc.setup(s)

			tt := ui.NewTester(ShellView(s), 960, 640)
			tt.Frame()
			if err := tt.Click(tc.label); err != nil {
				t.Fatalf("点击 %q 失败: %v", tc.label, err)
			}
			q.wait(t, 1)
			tt.Frame()

			if gotKeyword != tc.label {
				t.Fatalf("搜索关键词 = %q, want %q", gotKeyword, tc.label)
			}
			if s.query != tc.label || s.searchKeyword != tc.label {
				t.Fatalf("query=%q searchKeyword=%q", s.query, s.searchKeyword)
			}
			if s.searchState != stateLoaded {
				t.Fatalf("点击后应完成搜索，state=%v", s.searchState)
			}
			if !s.searchCommitted {
				t.Fatal("点击后应标记为已提交搜索")
			}
		})
	}
}

// 搜索请求成功即写历史（空结果也算用户真实搜过）；失败不写。
func TestSearchSuccessRecordsHistory(t *testing.T) {
	s := newTestShell(ShellDeps{})
	var recorded []string
	s.deps.RecordSearch = func(keyword string) ([]string, error) {
		recorded = append(recorded, keyword)
		return []string{keyword}, nil
	}

	gen := s.beginSearch("晴天")
	s.applySearch(gen, []domain.SearchSong{song("1", "晴天")}, nil)
	if len(recorded) != 1 || recorded[0] != "晴天" {
		t.Fatalf("命中结果应写历史，实际 %v", recorded)
	}

	gen = s.beginSearch("找不到")
	s.applySearch(gen, nil, nil)
	if len(recorded) != 2 || recorded[1] != "找不到" {
		t.Fatalf("空结果也算搜索成功，应写历史，实际 %v", recorded)
	}

	gen = s.beginSearch("出错")
	s.applySearch(gen, nil, errors.New("timeout"))
	if len(recorded) != 2 {
		t.Fatalf("失败不应写历史，实际 %v", recorded)
	}

	// 迟到的旧响应不写历史。
	old := s.beginSearch("旧关键词")
	s.beginSearch("新关键词")
	s.applySearch(old, []domain.SearchSong{song("2", "旧")}, nil)
	if len(recorded) != 2 {
		t.Fatalf("作废的响应不应写历史，实际 %v", recorded)
	}
}

// 写历史后界面状态同步更新（新词置顶）。
func TestRecordSearchUpdatesHistoryState(t *testing.T) {
	s := newTestShell(ShellDeps{
		RecordSearch: func(keyword string) ([]string, error) {
			return []string{keyword, "晴天"}, nil
		},
	})
	s.history = []string{"晴天"}
	s.historyState = stateLoaded

	gen := s.beginSearch("夜曲")
	s.applySearch(gen, []domain.SearchSong{song("1", "夜曲")}, nil)
	if s.historyState != stateLoaded || len(s.history) != 2 || s.history[0] != "夜曲" {
		t.Fatalf("历史未更新：state=%v terms=%v", s.historyState, s.history)
	}
}

// 清空历史按钮清状态并落盘。
func TestClearHistoryButton(t *testing.T) {
	cleared := false
	s := newTestShell(ShellDeps{
		ClearSearchHistory: func() error { cleared = true; return nil },
	})
	s.page = pageSearch
	s.searchStarted = true
	s.history = []string{"晴天"}
	s.historyState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("清空历史"); err != nil {
		t.Fatalf("点击清空历史失败: %v", err)
	}
	tt.Frame()
	if !cleared {
		t.Fatal("清空历史未落盘")
	}
	if s.historyState != stateEmpty || len(s.history) != 0 {
		t.Fatalf("清空后 state=%v history=%v", s.historyState, s.history)
	}
	if !tt.HasText("还没有搜索历史") {
		t.Fatalf("空态文案未渲染：%v", tt.Texts())
	}
}

// 提交搜索后联想区收起，结果列表优先。
func TestCommittedSearchHidesSuggestions(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.suggestInput = "晴天"
	s.suggestWords = []string{"晴天 live"}
	s.suggestState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("晴天 live") {
		t.Fatalf("未提交时应显示联想；已渲染：%v", tt.Texts())
	}

	s.beginSearch("晴天")
	tt.Frame()
	if tt.HasText("晴天 live") {
		t.Fatal("提交后应隐藏联想")
	}
}

// 未接线（deps 为 nil）时三个区块都显示「未接入」，不 panic。
func TestSearchBlocksUnavailableWithoutDeps(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.searchStarted = true
	s.loadHotSearches()
	s.loadSearchHistory()

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("未接入热搜服务") || !tt.HasText("未接入搜索历史") {
		t.Fatalf("未接线文案未渲染：%v", tt.Texts())
	}
}

// ---------------- 结果分页 / 清除按钮 ----------------

// SearchPage 接入时：首页 hasMore=true 显示「加载更多」，点击后追加下一页，
// 末页 hasMore=false 后按钮消失（对齐上游 SearchPage.qml 的 loadMore）。
func TestSearchLoadMorePagination(t *testing.T) {
	q := newCallbackQueue()
	var pages []uint32
	s := newTestShell(ShellDeps{
		Update: q.update,
		SearchPage: func(ctx context.Context, keyword string, page, size uint32) ([]domain.SearchSong, bool, error) {
			pages = append(pages, page)
			if page == 1 {
				return []domain.SearchSong{song("1", "第一页甲"), song("2", "第一页乙")}, true, nil
			}
			return []domain.SearchSong{song("3", "第二页丙")}, false, nil
		},
	})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "测试"
	s.doSearch()
	q.wait(t, 1)
	if s.searchState != stateLoaded || len(s.results) != 2 || !s.searchHasMore {
		t.Fatalf("首屏：state=%v results=%d hasMore=%v", s.searchState, len(s.results), s.searchHasMore)
	}

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("加载更多") {
		t.Fatalf("应显示「加载更多」；已渲染：%v", tt.Texts())
	}
	if err := tt.Click("加载更多"); err != nil {
		t.Fatalf("点击加载更多失败: %v", err)
	}
	q.wait(t, 1)
	if len(s.results) != 3 || s.searchHasMore {
		t.Fatalf("追加后：results=%d hasMore=%v", len(s.results), s.searchHasMore)
	}
	if len(pages) != 2 || pages[0] != 1 || pages[1] != 2 {
		t.Fatalf("请求页码=%v，期望 [1 2]", pages)
	}
	tt.Frame()
	if !tt.HasText("第二页丙") {
		t.Fatal("第二页结果未渲染")
	}
	if tt.HasText("加载更多") {
		t.Fatal("没有更多时不应再显示「加载更多」")
	}
}

// 清除按钮：点击后输入框清空、结果清空、回到 idle（热搜/历史重新可见）。
func TestSearchClearButtonResets(t *testing.T) {
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update: q.update,
		Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
			return []domain.SearchSong{song("1", "结果"+keyword)}, nil
		},
	})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.doSearch()
	q.wait(t, 1)

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("结果晴天") {
		t.Fatalf("结果未渲染；已渲染：%v", tt.Texts())
	}
	if err := tt.Click("清除"); err != nil {
		t.Fatalf("点击清除失败: %v", err)
	}
	tt.Frame()
	if strings.TrimSpace(s.query) != "" {
		t.Fatalf("清除后 query=%q", s.query)
	}
	if s.searchState != stateIdle || len(s.results) != 0 {
		t.Fatalf("清除后 state=%v results=%d", s.searchState, len(s.results))
	}
	if tt.HasText("结果晴天") {
		t.Fatal("清除后不应还显示旧结果")
	}
}
