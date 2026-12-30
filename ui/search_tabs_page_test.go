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

// ---- 分页：非歌曲页签「加载更多」按页追加 ----

func TestSearchAlbumTabLoadMore(t *testing.T) {
	q := newCallbackQueue()
	var pages []uint32
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchAlbums: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			pages = append(pages, page)
			ps := uint32(2)
			if page == 1 {
				return &domain.Page[domain.AlbumSummary]{
					Page: &page, PageSize: &ps, Total: ptrU64(3),
					Items: []domain.AlbumSummary{albumSummary(1, "甲"), albumSummary(2, "乙")},
				}, nil
			}
			return &domain.Page[domain.AlbumSummary]{
				Page: &page, PageSize: &ps, Total: ptrU64(3),
				Items: []domain.AlbumSummary{albumSummary(3, "丙")},
			}, nil
		},
	}, searchTabAlbums)
	if s.albumSearch.state != stateLoaded || len(s.albumSearch.rows) != 2 || !s.albumSearch.hasMore() {
		t.Fatalf("首屏：state=%v rows=%d hasMore=%v", s.albumSearch.state, len(s.albumSearch.rows), s.albumSearch.hasMore())
	}
	if !tt.HasText("加载更多") {
		t.Fatalf("应显示「加载更多」：%v", tt.Texts())
	}
	if err := tt.Click("加载更多"); err != nil {
		t.Fatalf("点击加载更多失败: %v", err)
	}
	q.waitUntil(t, 2*time.Second, func() bool { return len(s.albumSearch.rows) == 3 })
	tt.Frame()
	if len(s.albumSearch.rows) != 3 || s.albumSearch.hasMore() {
		t.Fatalf("追加后：rows=%d hasMore=%v", len(s.albumSearch.rows), s.albumSearch.hasMore())
	}
	if len(pages) != 2 || pages[0] != 1 || pages[1] != 2 {
		t.Fatalf("请求页=%v，期望 [1 2]", pages)
	}
}

// ---- 空态：非歌曲页签空结果显示可执行空态文案 ----

func TestSearchAlbumTabEmpty(t *testing.T) {
	q := newCallbackQueue()
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchAlbums: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			return albumPageOf(nil, page, size, 0), nil
		},
	}, searchTabAlbums)
	if s.albumSearch.state != stateEmpty {
		t.Fatalf("state=%v", s.albumSearch.state)
	}
	if !tt.HasText("还没有找到相关专辑") {
		t.Fatalf("空态文案未渲染：%v", tt.Texts())
	}
}

// ---- 错态：非歌曲页签失败只影响自己并给可读原因 ----

func TestSearchAlbumTabError(t *testing.T) {
	q := newCallbackQueue()
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchAlbums: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			return nil, errors.New("connection reset\nstack")
		},
	}, searchTabAlbums)
	if s.albumSearch.state != stateError {
		t.Fatalf("state=%v", s.albumSearch.state)
	}
	if !tt.HasText("加载失败") {
		t.Fatalf("错态文案未渲染：%v", tt.Texts())
	}
	if strings.Contains(s.albumSearch.err, "stack") {
		t.Fatalf("错误文案泄露堆栈: %q", s.albumSearch.err)
	}
}

// ---- 切页签竞态：迟到的旧页签响应只落到自己的页签，不覆盖当前页签 ----

func TestSearchTabSwitchRaceIsolated(t *testing.T) {
	q := newCallbackQueue()
	release := make(chan struct{})
	s := newTestShell(ShellDeps{
		Update: q.update,
		SearchAlbums: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			<-release // 挂起，模拟迟到
			return albumPageOf([]domain.AlbumSummary{albumSummary(1, "迟到的专辑")}, page, size, 1), nil
		},
		SearchArtists: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.ArtistSummary], error) {
			id := uint64(9)
			return &domain.Page[domain.ArtistSummary]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.ArtistSummary{{ID: &id, Name: "新歌手"}},
			}, nil
		},
	})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.searchKeyword = "晴天"
	s.suggestInput = "晴天"
	s.searchCommitted = true
	s.searchState = stateLoaded
	s.results = mapRows([]domain.SearchSong{song("0", "晴天")})
	s.searchTab = searchTabAlbums

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame() // 触发专辑加载（挂起）

	// 切到歌手页签：歌手先返回。
	s.searchTab = searchTabArtists
	tt.Frame()
	q.wait(t, 1) // 歌手回调
	tt.Frame()
	if s.artistSearch.state != stateLoaded || len(s.artistSearch.rows) != 1 || s.artistSearch.rows[0].Name != "新歌手" {
		t.Fatalf("歌手页签未按预期加载：state=%v rows=%v", s.artistSearch.state, s.artistSearch.rows)
	}

	// 放行迟到的专辑响应：只落到专辑页签，当前歌手页签与歌曲结果不受影响。
	close(release)
	q.wait(t, 1)
	if s.albumSearch.state != stateLoaded || len(s.albumSearch.rows) != 1 || s.albumSearch.rows[0].Title != "迟到的专辑" {
		t.Fatalf("迟到专辑未落到专辑页签：state=%v rows=%v", s.albumSearch.state, s.albumSearch.rows)
	}
	if s.artistSearch.rows[0].Name != "新歌手" {
		t.Fatalf("迟到专辑串了歌手页签：%v", s.artistSearch.rows)
	}
	if s.searchState != stateLoaded || len(s.results) != 1 || s.results[0].Title != "晴天" {
		t.Fatalf("迟到专辑串了歌曲结果：state=%v results=%v", s.searchState, s.results)
	}
}

// ---- 键盘回车发起搜索并写入历史 ----

func TestSearchEnterSubmitsAndRecordsHistory(t *testing.T) {
	q := newCallbackQueue()
	var recorded []string
	s := newTestShell(ShellDeps{
		Update: q.update,
		Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
			return []domain.SearchSong{song("1", keyword)}, nil
		},
		RecordSearch: func(keyword string) ([]string, error) {
			recorded = append(recorded, keyword)
			return []string{keyword}, nil
		},
	})
	s.page = pageSearch
	s.searchStarted = true

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if err := tt.Click("搜索关键词"); err != nil {
		t.Fatalf("聚焦搜索框失败: %v", err)
	}
	// 在输入框里敲入关键词并回车。
	s.query = "晴天"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	q.wait(t, 1) // 搜索回调
	tt.Frame()

	if s.searchKeyword != "晴天" || s.searchState != stateLoaded {
		t.Fatalf("回车未发起搜索：keyword=%q state=%v", s.searchKeyword, s.searchState)
	}
	if len(recorded) != 1 || recorded[0] != "晴天" {
		t.Fatalf("搜索成功应写历史：%v", recorded)
	}
}
