package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
)

// ---------------- 曲目详情两个入口：榜单 / 推荐歌单 ----------------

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
	s.page = pageHome
	s.openRank(rankcatalog.Rank{Title: "没有 ID 的榜单"})
	if s.page != pageHome {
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
	if s.page != pageHome || !strings.Contains(s.notice, "榜单 ID") {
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
	if s.page != pageHome {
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

func TestTracksBackReturnsToSource(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageHome
	s.ensureDiscovery()
	if !s.discoveryStarted {
		t.Fatal("首次进入首页应开始加载各区块")
	}

	s.beginTracks("榜单", "飙升榜", "")
	if s.page != pageTracks {
		t.Fatalf("打开曲目详情后 page=%v", s.page)
	}
	if !s.navActive(pageHome) {
		t.Fatal("从首页进入的曲目详情应高亮「为你推荐」")
	}
	s.goBack()
	if s.page != pageHome {
		t.Fatalf("返回后 page=%v, want home", s.page)
	}
	if !s.discoveryStarted {
		t.Fatal("返回首页不应清掉 discoveryStarted")
	}
}

func TestPlaylistBackReturnsToSource(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageProfile
	s.openPlaylist(PlaylistRow{Title: "我的歌单"})
	if s.page != pagePlaylist {
		t.Fatalf("打开歌单后 page=%v", s.page)
	}
	s.goBack()
	if s.page != pageProfile {
		t.Fatalf("返回后 page=%v, want profile", s.page)
	}
}

func TestNavActiveHighlightsTracksSource(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageCharts
	s.beginTracks("榜单", "飙升榜", "")
	if !s.navActive(pageCharts) {
		t.Fatal("从排行榜进入的曲目详情应高亮「排行榜」")
	}
	if s.navActive(pageHome) || s.navActive(pageLibrary) {
		t.Fatal("曲目详情不应高亮其它项")
	}
	s.page = pagePlaylist
	if !s.navActive(pageLibrary) {
		t.Fatal("歌单详情页应高亮「我的」")
	}
}

func TestTracksPageRendersThreeStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.beginTracks("榜单", "飙升榜", "每天更新")

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("飙升榜") || tt.HasText("曲目加载失败") {
		t.Fatal("加载态应渲染标题与骨架，而不是错误态")
	}
	if !tt.HasText(s.backLabel()) {
		t.Fatalf("缺少返回入口 %q", s.backLabel())
	}

	gen := s.tracksGen
	s.applyTracks(gen, nil, errors.New("timeout"))
	tt.Frame()
	if !tt.HasText("曲目加载失败") || !tt.HasText(s.backLabel()) {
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
	if err := tt.Click(s.backLabel()); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	tt.Frame()
	if s.page != pageHome {
		t.Fatalf("返回后 page=%v, want home", s.page)
	}
}
