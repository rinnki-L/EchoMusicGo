package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// albumPageOf 造一页专辑搜索结果，供页签测试使用。
func albumPageOf(items []domain.AlbumSummary, page, size uint32, total uint64) *domain.Page[domain.AlbumSummary] {
	p, s, t := page, size, total
	return &domain.Page[domain.AlbumSummary]{Page: &p, PageSize: &s, Total: &t, Items: items}
}

func albumSummary(id uint64, title string) domain.AlbumSummary {
	return domain.AlbumSummary{ID: &id, Title: title, CoverURL: "https://x/c.jpg"}
}

// 切到「专辑」页签加载专辑结果，歌曲结果保持不动；切回「歌曲」仍是原歌曲列表。
func TestSearchTabsSwitchKeepsResultsIndependent(t *testing.T) {
	q := newCallbackQueue()
	albumCalls := 0
	s := newTestShell(ShellDeps{
		Update: q.update,
		Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
			return []domain.SearchSong{song("1", "晴天")}, nil
		},
		SearchAlbums: func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error) {
			albumCalls++
			return albumPageOf([]domain.AlbumSummary{albumSummary(5, "叶惠美")}, page, pageSize, 1), nil
		},
	})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.doSearch()
	q.wait(t, 1) // 歌曲首屏

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("晴天") {
		t.Fatalf("歌曲结果未渲染：%v", tt.Texts())
	}

	// 切到专辑页签：惰性加载专辑第 1 页。
	s.searchTab = searchTabAlbums
	tt.Frame()   // 本帧触发加载
	q.wait(t, 1) // 专辑回调
	tt.Frame()
	if s.albumSearch.state != stateLoaded || len(s.albumSearch.rows) != 1 {
		t.Fatalf("专辑页签状态：state=%v rows=%d", s.albumSearch.state, len(s.albumSearch.rows))
	}
	if !tt.HasText("叶惠美") {
		t.Fatalf("专辑结果未渲染：%v", tt.Texts())
	}
	// 歌曲结果不应被清掉。
	if s.searchState != stateLoaded || len(s.results) != 1 {
		t.Fatalf("切页签影响了歌曲结果：state=%v results=%d", s.searchState, len(s.results))
	}
	// 专辑只加载一次：再画一帧不再请求。
	tt.Frame()
	if albumCalls != 1 {
		t.Fatalf("专辑应只请求一次，实际 %d", albumCalls)
	}

	// 切回歌曲：显示歌曲、隐藏专辑。
	s.searchTab = searchTabSongs
	tt.Frame()
	if !tt.HasText("晴天") || tt.HasText("叶惠美") {
		t.Fatalf("切回歌曲页签显示不对：%v", tt.Texts())
	}
}

// 迟到响应按页签 gen 丢弃：旧关键词的专辑结果不覆盖新状态。
func TestSearchTabStaleResponseDiscarded(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tab := &s.albumSearch
	tab.keyword = "新词"
	tab.gen = 7
	stale := albumPageOf([]domain.AlbumSummary{albumSummary(1, "旧专辑")}, 1, 30, 1)
	applySearchTab(tab, 6, 1, stale, nil) // gen 过期
	if tab.state == stateLoaded || len(tab.rows) != 0 {
		t.Fatalf("过期响应不应落地：state=%v rows=%d", tab.state, len(tab.rows))
	}
	fresh := albumPageOf([]domain.AlbumSummary{albumSummary(2, "新专辑")}, 1, 30, 1)
	applySearchTab(tab, 7, 1, fresh, nil)
	if tab.state != stateLoaded || len(tab.rows) != 1 || tab.rows[0].Title != "新专辑" {
		t.Fatalf("新响应未生效：state=%v rows=%v", tab.state, tab.rows)
	}
}

// 新搜索（改词重搜）会清空所有非歌曲页签，避免旧关键词的结果串到新搜索。
func TestNewSearchResetsSearchTabs(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.albumSearch.keyword = "旧词"
	s.albumSearch.state = stateLoaded
	s.albumSearch.rows = []domain.AlbumSummary{albumSummary(1, "旧专辑")}
	s.lyricSearch.keyword = "旧词"
	s.lyricSearch.state = stateLoaded

	s.beginSearch("新词")
	if s.albumSearch.state != stateIdle || s.albumSearch.keyword != "" || len(s.albumSearch.rows) != 0 {
		t.Fatalf("专辑页签未重置：state=%v keyword=%q rows=%d", s.albumSearch.state, s.albumSearch.keyword, len(s.albumSearch.rows))
	}
	if s.lyricSearch.state != stateIdle || s.lyricSearch.keyword != "" {
		t.Fatalf("歌词页签未重置：state=%v keyword=%q", s.lyricSearch.state, s.lyricSearch.keyword)
	}
}

// 各页签三态独立：专辑页签报错不影响已加载的歌曲结果，切到专辑显示错误文案。
func TestSearchTabErrorIsIsolated(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.searchKeyword = "晴天"
	s.suggestInput = "晴天"
	s.searchCommitted = true
	s.searchState = stateLoaded
	s.results = mapRows([]domain.SearchSong{song("1", "晴天")})
	s.albumSearch.keyword = "晴天"
	s.albumSearch.state = stateError
	s.albumSearch.err = "网络打不开"
	s.searchTab = searchTabAlbums

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("加载失败") {
		t.Fatalf("专辑错误态未渲染：%v", tt.Texts())
	}
	// 歌曲状态未被专辑错误污染。
	if s.searchState != stateLoaded || len(s.results) != 1 {
		t.Fatalf("歌曲结果被连累：state=%v results=%d", s.searchState, len(s.results))
	}
}

// 未接入专辑搜索服务时页签显示诚实空态，不 panic、不造假结果。
func TestSearchAlbumTabUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.searchKeyword = "晴天"
	s.suggestInput = "晴天"
	s.searchCommitted = true
	s.searchState = stateLoaded
	s.results = mapRows([]domain.SearchSong{song("1", "晴天")})
	s.searchTab = searchTabAlbums

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame() // 触发 ensure → deps 为 nil → unavailable
	tt.Frame()
	if s.albumSearch.state != stateUnavailable {
		t.Fatalf("state=%v", s.albumSearch.state)
	}
	if !tt.HasText("未接入专辑搜索服务") {
		t.Fatalf("未接入文案未渲染：%v", tt.Texts())
	}
}
