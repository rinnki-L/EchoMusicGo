package ui

import (
	"context"
	"testing"
	"time"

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

// 未接入 MV 搜索服务时页签显示诚实文案（不再说「MV 功能待接入」）。
func TestSearchMvTabUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.searchKeyword = "晴天"
	s.suggestInput = "晴天"
	s.searchCommitted = true
	s.searchState = stateLoaded
	s.results = mapRows([]domain.SearchSong{song("1", "晴天")})
	s.searchTab = searchTabMvs

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame() // 触发 ensure → deps.SearchMvs 为 nil → unavailable
	tt.Frame()
	if s.mvSearch.state != stateUnavailable {
		t.Fatalf("state=%v", s.mvSearch.state)
	}
	if !tt.HasText("未接入 MV 搜索服务") {
		t.Fatalf("MV 未接入文案未渲染：%v", tt.Texts())
	}
}

// 「用户」页签没有上游端点：诚实显示「暂不支持用户搜索」，不伪造列表。
func TestSearchUserTabUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.searchKeyword = "晴天"
	s.suggestInput = "晴天"
	s.searchCommitted = true
	s.searchState = stateLoaded
	s.results = mapRows([]domain.SearchSong{song("1", "晴天")})
	s.searchTab = searchTabUsers

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame() // 触发 ensure → fetch 为 nil → unavailable
	tt.Frame()
	if s.userSearch.state != stateUnavailable {
		t.Fatalf("state=%v", s.userSearch.state)
	}
	if !tt.HasText("暂不支持用户搜索") {
		t.Fatalf("用户页签未接入文案未渲染：%v", tt.Texts())
	}
	// 页签栏包含「用户」。
	if !tt.HasText("用户") {
		t.Fatalf("页签栏缺少「用户」：%v", tt.Texts())
	}
}

// ---- commit 3：结果卡片 / 歌词摘要 / MV 封面时长 ----

// renderSearchTabShell 造一个已提交搜索、指定页签的搜索页，等页签首屏回调后
// 返回 Tester，供卡片/行渲染断言复用。
func renderSearchTabShell(t *testing.T, q *callbackQueue, deps ShellDeps, tab int) (*Shell, *ui.Tester) {
	t.Helper()
	deps.Update = q.update
	s := newTestShell(deps)
	s.page = pageSearch
	s.searchStarted = true
	s.query = "晴天"
	s.searchKeyword = "晴天"
	s.suggestInput = "晴天"
	s.searchCommitted = true
	s.searchState = stateLoaded
	s.results = mapRows([]domain.SearchSong{song("0", "晴天")})
	s.searchTab = tab
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()   // 触发页签懒加载
	q.wait(t, 1) // 页签首屏回调
	tt.Frame()
	return s, tt
}

func TestSearchAlbumTabRendersCards(t *testing.T) {
	q := newCallbackQueue()
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchAlbums: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			return albumPageOf([]domain.AlbumSummary{albumSummary(5, "叶惠美")}, page, size, 1), nil
		},
	}, searchTabAlbums)
	if s.albumSearch.state != stateLoaded {
		t.Fatalf("album state=%v", s.albumSearch.state)
	}
	if !tt.HasText("叶惠美") {
		t.Fatalf("专辑卡未渲染：%v", tt.Texts())
	}
}

func TestSearchArtistTabRendersCards(t *testing.T) {
	q := newCallbackQueue()
	_, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchArtists: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.ArtistSummary], error) {
			id, songs := uint64(9), uint64(600)
			return &domain.Page[domain.ArtistSummary]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.ArtistSummary{{ID: &id, Name: "周杰伦", AvatarURL: "https://a/x.jpg", SongCount: &songs}},
			}, nil
		},
	}, searchTabArtists)
	if !tt.HasText("周杰伦") {
		t.Fatalf("歌手卡未渲染：%v", tt.Texts())
	}
	if !tt.HasText("600 首") {
		t.Fatalf("歌手卡副文本未渲染：%v", tt.Texts())
	}
}

func TestSearchPlaylistTabRendersCards(t *testing.T) {
	q := newCallbackQueue()
	_, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchPlaylists: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.PlaylistSummary], error) {
			id, songs := uint64(9), uint32(50)
			return &domain.Page[domain.PlaylistSummary]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.PlaylistSummary{{ID: &id, Title: "热歌", CreatorName: "小编", CoverURL: "https://s/x.jpg", SongCount: &songs}},
			}, nil
		},
	}, searchTabPlaylists)
	if !tt.HasText("热歌") {
		t.Fatalf("歌单卡未渲染：%v", tt.Texts())
	}
	if !tt.HasText("小编") {
		t.Fatalf("歌单卡副文本未渲染：%v", tt.Texts())
	}
}

func TestSearchLyricTabShowsExcerpt(t *testing.T) {
	q := newCallbackQueue()
	_, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchLyrics: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.LyricHit], error) {
			return &domain.Page[domain.LyricHit]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.LyricHit{{
					Song:    domain.SongSummary{ID: "1", Title: "晴天", Artists: []domain.ArtistRef{{Name: "周杰伦"}}},
					Excerpt: "故事的小黄花",
				}},
			}, nil
		},
	}, searchTabLyrics)
	if !tt.HasText("晴天") || !tt.HasText("故事的小黄花") {
		t.Fatalf("歌词摘要未渲染：%v", tt.Texts())
	}
}

func TestSearchMvTabShowsCoverAndDuration(t *testing.T) {
	q := newCallbackQueue()
	_, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchMvs: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.MvSummary], error) {
			dur := uint64(269000)
			return &domain.Page[domain.MvSummary]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.MvSummary{{Title: "晴天 MV", DurationMS: &dur, ThumbnailFile: "https://p/x.jpg"}},
			}, nil
		},
	}, searchTabMvs)
	if !tt.HasText("晴天 MV") {
		t.Fatalf("MV 标题未渲染：%v", tt.Texts())
	}
	if !tt.HasText("4:29") {
		t.Fatalf("MV 时长未渲染：%v", tt.Texts())
	}
}

func ptrU64(v uint64) *uint64 { return &v }

// ---- commit 4：结果跳转 ----

func TestSearchAlbumCardOpensAlbum(t *testing.T) {
	q := newCallbackQueue()
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchAlbums: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			return albumPageOf([]domain.AlbumSummary{albumSummary(5, "叶惠美")}, page, size, 1), nil
		},
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) { return albumInfoOf(id, "叶惠美"), nil },
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf[domain.SearchSong](nil, 0, 1, 0), nil
		},
	}, searchTabAlbums)
	if err := tt.Click("叶惠美"); err != nil {
		t.Fatalf("点击专辑卡失败: %v", err)
	}
	q.wait(t, 2) // 专辑详情 + 曲目
	tt.Frame()
	if s.page != pageAlbum || s.albumID != 5 {
		t.Fatalf("点专辑卡后 page=%v id=%d", s.page, s.albumID)
	}
}

func TestSearchPlaylistCardOpensPlaylist(t *testing.T) {
	q := newCallbackQueue()
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchPlaylists: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.PlaylistSummary], error) {
			id, songs := uint64(9), uint32(50)
			return &domain.Page[domain.PlaylistSummary]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.PlaylistSummary{{ID: &id, GlobalID: "g-1", Title: "热歌", CoverURL: "https://s/x.jpg", SongCount: &songs}},
			}, nil
		},
		CollectedPlaylistTracks: func(ctx context.Context, gid string) ([]PlaylistTrackRow, error) {
			if gid != "g-1" {
				t.Fatalf("公开歌单 gid=%q", gid)
			}
			return nil, nil
		},
	}, searchTabPlaylists)
	if err := tt.Click("热歌"); err != nil {
		t.Fatalf("点击歌单卡失败: %v", err)
	}
	q.wait(t, 1) // 公开歌单曲目
	tt.Frame()
	if s.page != pagePlaylist {
		t.Fatalf("点歌单卡后 page=%v", s.page)
	}
	if s.detailRow.GlobalID != "g-1" {
		t.Fatalf("detailRow.GlobalID=%q", s.detailRow.GlobalID)
	}
	if s.canManagePlaylist() {
		t.Fatal("公开歌单不应可管理（改名/删除）")
	}
}

func TestSearchLyricRowPlaysSong(t *testing.T) {
	q := newCallbackQueue()
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchLyrics: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.LyricHit], error) {
			return &domain.Page[domain.LyricHit]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.LyricHit{{
					Song:    domain.SongSummary{ID: "77", Title: "晴天", Artists: []domain.ArtistRef{{Name: "周杰伦"}}},
					Excerpt: "故事的小黄花",
				}},
			}, nil
		},
	}, searchTabLyrics)
	if err := tt.Click("晴天"); err != nil {
		t.Fatalf("点击歌词行失败: %v", err)
	}
	tt.Frame()
	if !s.hasPlaying || s.nowPlaying.ID != "77" {
		t.Fatalf("歌词行点击应播放该歌：hasPlaying=%v now=%q", s.hasPlaying, s.nowPlaying.ID)
	}
}

func TestSearchMvRowOpensMvPage(t *testing.T) {
	q := newCallbackQueue()
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchMvs: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.MvSummary], error) {
			dur := uint64(269000)
			id := uint64(123)
			return &domain.Page[domain.MvSummary]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.MvSummary{{ID: &id, Hash: "abc", Title: "晴天 MV", DurationMS: &dur}},
			}, nil
		},
	}, searchTabMvs)
	if err := tt.Click("晴天 MV"); err != nil {
		t.Fatalf("点击 MV 行失败: %v", err)
	}
	tt.Frame()
	if s.page != pageMV {
		t.Fatalf("点击 MV 行应进入 MV 页，page=%v", s.page)
	}
	if s.mvID != "123" || s.mvHash != "abc" {
		t.Fatalf("MV 摘要未带入: id=%q hash=%q", s.mvID, s.mvHash)
	}
}

func TestSearchArtistCardOpensArtist(t *testing.T) {
	q := newCallbackQueue()
	s, tt := renderSearchTabShell(t, q, ShellDeps{
		SearchArtists: func(ctx context.Context, kw string, page, size uint32) (*domain.Page[domain.ArtistSummary], error) {
			id := uint64(9)
			return &domain.Page[domain.ArtistSummary]{
				Page: &page, PageSize: &size, Total: ptrU64(1),
				Items: []domain.ArtistSummary{{ID: &id, Name: "周杰伦"}},
			}, nil
		},
		ArtistDetail: func(ctx context.Context, id uint64) (*ArtistInfo, error) { return artistInfoOf(id, "周杰伦"), nil },
		ArtistSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf[domain.SearchSong](nil, 0, 1, 0), nil
		},
	}, searchTabArtists)
	if err := tt.Click("周杰伦"); err != nil {
		t.Fatalf("点击歌手卡失败: %v", err)
	}
	q.wait(t, 2) // 歌手详情 + 歌曲
	tt.Frame()
	if s.page != pageArtist || s.artistID != 9 {
		t.Fatalf("点歌手卡后 page=%v id=%d", s.page, s.artistID)
	}
}

func TestOpenLyricHitPlaysTargetSongDirectly(t *testing.T) {
	got := make(chan domain.SearchSong, 1)
	s := newTestShell(ShellDeps{
		Play: func(_ context.Context, song domain.SearchSong) error {
			got <- song
			return nil
		},
	})
	s.queue = newLocalQueue(song("1", "队列里的歌"))
	s.queue.SetIndex(0)
	s.openLyricHit(domain.LyricHit{Song: domain.SongSummary{ID: "2", Title: "歌词命中", Hash: "h"}})
	select {
	case song := <-got:
		if song.ID != "2" {
			t.Fatalf("歌词命中应直接播放目标歌，实际 %+v", song)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("歌词命中未触发播放")
	}
	// 下一帧 syncQueueCurrent 不能把直接播放目标拉回旧队列曲。
	s.syncQueueCurrent()
	if s.nowPlaying.ID != "2" {
		t.Fatalf("歌词命中 syncQueueCurrent 后 nowPlaying=%q want 2", s.nowPlaying.ID)
	}
	if cur, ok := s.queue.Current(); !ok || cur.ID != "2" {
		t.Fatalf("歌词命中后队列当前曲应为目标歌: %+v ok=%v", cur, ok)
	}
}
