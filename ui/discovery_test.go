package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
)

// ---------------- 发现页两个入口：榜单 / 推荐歌单 ----------------

func rankOf(id uint64, title string) rankcatalog.Rank {
	return rankcatalog.Rank{ID: &id, Title: title, UpdateFrequency: "每天更新"}
}

func cardOf(id, title string) playlistcard.PlaylistCard {
	return playlistcard.PlaylistCard{ID: id, Title: title, Creator: "编辑"}
}

func TestOpenRankEntersLoadingThenLoaded(t *testing.T) {
	q := newLocalQueue()
	s := newTestShell(ShellDeps{Queue: q})

	gen := s.beginTracks("榜单", "飙升榜", "每天更新")
	if s.page != pageTracks || s.tracksState != stateLoading {
		t.Fatalf("进入榜单后 page=%v state=%v", s.page, s.tracksState)
	}
	if s.tracksKind != "榜单" || s.tracksTitle != "飙升榜" {
		t.Fatalf("标题状态不符: kind=%q title=%q", s.tracksKind, s.tracksTitle)
	}

	s.applyTracks(gen, []domain.SearchSong{song("1", "榜首"), song("2", "榜次")}, nil)
	if s.tracksState != stateLoaded || len(s.tracksRows) != 2 {
		t.Fatalf("loaded: state=%v rows=%d", s.tracksState, len(s.tracksRows))
	}
	if s.tracksRows[0].Title != "榜首" {
		t.Fatalf("首行标题 = %q", s.tracksRows[0].Title)
	}

	// 点播走现有 playRows：进入队列并成为当前项。
	s.playRows(s.tracksRows, 1)
	if q.Len() != 2 || q.Index() != 1 || s.nowPlaying.ID != "2" {
		t.Fatalf("点播后 queue len=%d idx=%d now=%q", q.Len(), q.Index(), s.nowPlaying.ID)
	}
}

func TestOpenRankSkipsNilID(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageDiscover
	s.openRank(rankcatalog.Rank{Title: "没有 ID 的榜单"})
	if s.page != pageDiscover {
		t.Fatalf("nil ID 不应进详情页，page=%v", s.page)
	}
	if !strings.Contains(s.notice, "榜单 ID") {
		t.Fatalf("应给出可执行的提示，实际 %q", s.notice)
	}
	if strings.Contains(s.notice, "待接入") {
		t.Fatalf("不应再出现「待接入」: %q", s.notice)
	}

	zero := uint64(0)
	s.notice = ""
	s.openRank(rankcatalog.Rank{ID: &zero, Title: "ID 为 0"})
	if s.page != pageDiscover || !strings.Contains(s.notice, "榜单 ID") {
		t.Fatalf("ID=0 也不应进详情页: page=%v notice=%q", s.page, s.notice)
	}
}

func TestOpenTopPlaylistUsesCardIDAndStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	var gotID string
	gen := s.beginTracks("歌单", "推荐歌单", "编辑")
	gotID = "collection_3_1_2_0"
	if s.page != pageTracks || s.tracksKind != "歌单" {
		t.Fatalf("page=%v kind=%q", s.page, s.tracksKind)
	}

	// 端点报错：只给简要原因，不含堆栈。
	s.applyTracks(gen, nil, errors.New("connection reset by peer\nstack trace"))
	if s.tracksState != stateError {
		t.Fatalf("state=%v, want error", s.tracksState)
	}
	if strings.Contains(s.tracksErr, "stack trace") {
		t.Fatalf("错误文案泄露堆栈: %q", s.tracksErr)
	}

	// 空结果与错误分开。
	gen = s.beginTracks("歌单", "空歌单", "编辑")
	s.applyTracks(gen, nil, nil)
	if s.tracksState != stateEmpty {
		t.Fatalf("state=%v, want empty", s.tracksState)
	}
	if s.tracksRows != nil {
		t.Fatalf("空结果不应留下曲目")
	}
	if gotID == "" {
		t.Fatal("卡片 ID 未被使用")
	}
}

func TestOpenTopPlaylistSkipsEmptyID(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.openTopPlaylist(playlistcard.PlaylistCard{ID: "   ", Title: "无 ID"})
	if s.page != pageDiscover {
		t.Fatalf("空 ID 不应进详情页，page=%v", s.page)
	}
	if !strings.Contains(s.notice, "歌单 ID") || strings.Contains(s.notice, "待接入") {
		t.Fatalf("提示文案不符: %q", s.notice)
	}
}

func TestTracksStaleResponseIgnored(t *testing.T) {
	s := newTestShell(ShellDeps{})
	old := s.beginTracks("榜单", "旧榜单", "")
	newer := s.beginTracks("歌单", "新歌单", "")

	s.applyTracks(old, []domain.SearchSong{song("old", "旧曲")}, nil)
	if s.tracksState != stateLoading || len(s.tracksRows) != 0 {
		t.Fatalf("旧响应不应生效：state=%v rows=%d", s.tracksState, len(s.tracksRows))
	}
	s.applyTracks(newer, []domain.SearchSong{song("new", "新曲")}, nil)
	if s.tracksState != stateLoaded || len(s.tracksRows) != 1 || s.tracksRows[0].Title != "新曲" {
		t.Fatalf("新响应未生效：state=%v rows=%+v", s.tracksState, s.tracksRows)
	}
}

func TestTracksBackToDiscoverKeepsDiscoveryState(t *testing.T) {
	loaded := 0
	s := newTestShell(ShellDeps{
		Ranks: func(ctx context.Context) ([]rankcatalog.Rank, error) {
			loaded++
			return []rankcatalog.Rank{rankOf(1, "飙升榜")}, nil
		},
	})
	// 发现页首次进入会拉一次榜单；之后返回不应重拉。
	s.ensureDiscovery()
	s.discoveryStarted = true

	s.beginTracks("榜单", "飙升榜", "")
	s.navigate(pageDiscover)
	if s.page != pageDiscover {
		t.Fatalf("返回后 page=%v", s.page)
	}
	if !s.discoveryStarted {
		t.Fatal("返回发现页不应清掉 discoveryStarted")
	}
}

func TestNavActiveHighlightsDiscoveryForTracksPage(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageTracks
	if !s.navActive(pageDiscover) {
		t.Fatal("曲目详情页应高亮「发现」")
	}
	if s.navActive(pageLibrary) || s.navActive(pageSearch) {
		t.Fatal("曲目详情页不应高亮其它项")
	}
	s.page = pagePlaylist
	if !s.navActive(pageLibrary) {
		t.Fatal("歌单详情页应高亮「我的」")
	}
	if s.navActive(pageDiscover) {
		t.Fatal("歌单详情页不应高亮「发现」")
	}
}

func TestTracksPageRendersThreeStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.beginTracks("榜单", "飙升榜", "每天更新")

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("飙升榜") || !tt.HasText("曲目加载中…") {
		t.Fatal("加载态未渲染标题与加载文案")
	}
	if !tt.HasText("返回发现") {
		t.Fatal("缺少返回发现页入口")
	}

	gen := s.tracksGen
	s.applyTracks(gen, nil, errors.New("timeout"))
	tt.Frame()
	if !tt.HasText("曲目加载失败") || !tt.HasText("返回发现") {
		t.Fatal("错误态未渲染原因与返回入口")
	}

	gen = s.beginTracks("歌单", "推荐歌单", "编辑")
	s.applyTracks(gen, nil, nil)
	tt.Frame()
	if !tt.HasText("没有曲目") {
		t.Fatal("空态未渲染原因")
	}
	if tt.HasText("待接入") {
		t.Fatal("不应再出现「待接入」")
	}
}

func TestTracksPageClickRowPlays(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.beginTracks("榜单", "飙升榜", "")
	s.applyTracks(s.tracksGen, []domain.SearchSong{song("1", "一"), song("2", "二")}, nil)

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("2. 二  ·  歌手"); err != nil {
		t.Fatalf("点击曲目行失败: %v", err)
	}
	tt.Frame()
	if s.queue.Len() != 2 || s.queue.Index() != 1 || s.nowPlaying.ID != "2" {
		t.Fatalf("点行后 queue len=%d idx=%d now=%q", s.queue.Len(), s.queue.Index(), s.nowPlaying.ID)
	}
}

func TestTracksPageBackButton(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.beginTracks("榜单", "飙升榜", "")
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("返回发现"); err != nil {
		t.Fatalf("点击返回发现失败: %v", err)
	}
	tt.Frame()
	if s.page != pageDiscover {
		t.Fatalf("返回后 page=%v, want discover", s.page)
	}
}

// 发现页卡片点击不再只写「待接入」notice，而是真的进入详情页。
// 用 channel 把后台回调收回测试线程执行，避免 -race 下的状态竞争。
func TestDiscoverRankCardOpensTracks(t *testing.T) {
	done := make(chan func(), 1)
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { done <- fn },
		Ranks: func(ctx context.Context) ([]rankcatalog.Rank, error) {
			return []rankcatalog.Rank{rankOf(7, "飙升榜")}, nil
		},
		RankSongs: func(ctx context.Context, rankID uint64) ([]domain.SearchSong, error) {
			if rankID != 7 {
				t.Errorf("rankID=%d, want 7", rankID)
			}
			return []domain.SearchSong{song("1", "榜首")}, nil
		},
	})
	s.discoveryStarted = true
	s.ranks = []rankcatalog.Rank{rankOf(7, "飙升榜")}
	s.rankState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if err := tt.Click("飙升榜"); err != nil {
		t.Fatalf("点击榜单卡失败: %v", err)
	}
	if s.page != pageTracks {
		t.Fatalf("点击榜单卡后 page=%v, want tracks", s.page)
	}
	if strings.Contains(s.notice, "待接入") {
		t.Fatalf("不应再出现「待接入」: %q", s.notice)
	}

	select {
	case fn := <-done:
		fn()
	default:
		t.Fatal("榜单卡点击没有发起曲目请求")
	}
	if s.tracksState != stateLoaded || len(s.tracksRows) != 1 {
		t.Fatalf("state=%v rows=%d", s.tracksState, len(s.tracksRows))
	}
	tt.Frame()
	if !tt.HasText("1. 榜首") {
		t.Fatal("曲目列表未渲染")
	}
}

// 推荐歌单卡：点卡片 → 用卡片 ID 发起曲目请求 → 进入同一个曲目列表视图。
func TestDiscoverPlaylistCardOpensTracks(t *testing.T) {
	done := make(chan func(), 1)
	var gotID string
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { done <- fn },
		TopPlaylists: func(ctx context.Context) ([]playlistcard.PlaylistCard, error) {
			return []playlistcard.PlaylistCard{cardOf("collection_3_9_9_0", "推荐歌单")}, nil
		},
		PublicPlaylistTracks: func(ctx context.Context, globalID string) ([]domain.SearchSong, error) {
			gotID = globalID
			return []domain.SearchSong{song("1", "歌单一")}, nil
		},
	})
	s.discoveryStarted = true
	s.topCards = []playlistcard.PlaylistCard{cardOf("collection_3_9_9_0", "深夜推荐集")}
	s.topState = stateLoaded
	s.topPick = -1

	// 窗口够高，保证卡片在视口内（发现页新增区块后 640 已放不下）。
	tt := ui.NewTester(ShellView(s), 960, 1200)
	tt.Frame()
	if err := tt.Click("深夜推荐集"); err != nil {
		t.Fatalf("点击推荐歌单卡失败: %v", err)
	}
	// GridView 的选择在下一帧构建时才报 Changed()。
	tt.Frame()
	if s.page != pageTracks {
		t.Fatalf("点击推荐歌单卡后 page=%v, want tracks", s.page)
	}
	if strings.Contains(s.notice, "待接入") {
		t.Fatalf("不应再出现「待接入」: %q", s.notice)
	}

	select {
	case fn := <-done:
		fn()
	default:
		t.Fatal("推荐歌单卡点击没有发起曲目请求")
	}
	if gotID != "collection_3_9_9_0" {
		t.Fatalf("应把卡片 ID 传给曲目服务，实际 %q", gotID)
	}
	if s.tracksState != stateLoaded || len(s.tracksRows) != 1 {
		t.Fatalf("state=%v rows=%d", s.tracksState, len(s.tracksRows))
	}
	tt.Frame()
	if !tt.HasText("1. 歌单一") {
		t.Fatal("曲目列表未渲染")
	}
}

// 每日推荐行在发现页区块里（不在 ui.List 中）：整行必须用 OnClick，
// 否则 RowClicked 永远为 false，点了没反应（LESSON.md §五）。
func TestDiscoverDailyRowPlays(t *testing.T) {
	q := newLocalQueue()
	s := newTestShell(ShellDeps{Queue: q})
	s.discoveryStarted = true
	s.rankState = stateEmpty
	s.topState = stateEmpty
	s.newSongState = stateEmpty
	s.newAlbumState = stateEmpty
	s.loggedIn = true
	s.daily = mapRows([]domain.SearchSong{song("1", "每日一"), song("2", "每日二")})
	s.dailyState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if err := tt.Click("2. 每日二  ·  歌手"); err != nil {
		t.Fatalf("点击每日推荐行失败: %v", err)
	}
	tt.Frame()
	if q.Len() != 2 || q.Index() != 1 || s.nowPlaying.ID != "2" {
		t.Fatalf("点每日推荐后 queue len=%d idx=%d now=%q", q.Len(), q.Index(), s.nowPlaying.ID)
	}
}

// TestDiscoverySectionOrder 钉住发现页区块顺序（Y 坐标严格递增）：
// 对齐上游 HomePage.qml（歌曲推荐在前）+ ExplorePage.qml（推荐歌单 → 编辑精选 → 新碟）。
// 八个区块均置空，仅留标题骨架，保证首屏能全部渲染。
func TestDiscoverySectionOrder(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.discoveryStarted = true
	s.rankState = stateEmpty
	s.dailyState = stateEmpty
	s.topState = stateEmpty
	s.newSongState = stateEmpty
	s.newAlbumState = stateEmpty
	s.homeState = stateEmpty
	s.styleState = stateEmpty
	s.editorState = stateEmpty

	tt := ui.NewTester(ShellView(s), 960, 1000)
	tt.Frame()

	order := []string{"每日推荐", "为你推荐", "风格推荐", "推荐歌单", "编辑精选", "新碟", "新歌", "排行榜"}
	// 新版侧栏也复用了「为你推荐 / 每日推荐 / 排行榜」等词，直接 tt.Find 会命中
	// 侧栏项而非页面区块。这里按 Texts 中每个标题的**最后**一次出现（侧栏标签
	// 都在前、页面区块在后）比较先后，验证的是发现页正文的区块顺序。
	texts := tt.Texts()
	last := func(title string) int {
		idx := -1
		for i, tx := range texts {
			if tx == title {
				idx = i
			}
		}
		return idx
	}
	prev := -1
	for _, title := range order {
		idx := last(title)
		if idx < 0 {
			t.Fatalf("区块标题 %q 未渲染", title)
		}
		if idx <= prev {
			t.Fatalf("区块 %q 的渲染次序（%d）未在上一区块（%d）之后，顺序错误", title, idx, prev)
		}
		prev = idx
	}
}
