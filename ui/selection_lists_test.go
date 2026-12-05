package ui

// 各歌曲列表的多选入口：每日推荐 / 曲目详情（榜单、推荐歌单）/ 最近播放 /
// 歌手热门歌曲。每页都应能进入多选、点行选中、并让批量操作条出现；
// 收藏/加入歌单的实际网络写入由 selection_test.go 的共享状态机覆盖。

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// clickRowPrefix 点击第一条以 prefix 开头的可见文字（曲目行的 Label 包含
// 序号、歌名、歌手与时长，用前缀定位比拼完整字符串稳）。
func clickRowPrefix(t *testing.T, tt *ui.Tester, prefix string) {
	t.Helper()
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, prefix) {
			if err := tt.Click(text); err != nil {
				t.Fatalf("点击行 %q 失败: %v", text, err)
			}
			return
		}
	}
	t.Fatalf("找不到以 %q 开头的行：%v", prefix, tt.Texts())
}

func selectionDeps() ShellDeps {
	return ShellDeps{
		Play: func(context.Context, domain.SearchSong) error { return nil },
		SetFavoriteBatch: func(context.Context, []domain.SearchSong, bool) (int, error) {
			return 0, nil
		},
		AddPlaylistTracks: func(context.Context, uint64, []domain.SearchSong) error { return nil },
	}
}

func loadedDaily(deps ShellDeps) *Shell {
	s := newTestShell(deps)
	s.page = pageDaily
	s.discoveryStarted = true
	s.loggedIn = true
	s.daily = mapRows([]domain.SearchSong{
		song("d1", "晴天"), song("d2", "夜曲"),
	})
	s.dailyState = stateLoaded
	return s
}

func TestDailySelectionEntry(t *testing.T) {
	var played []string
	deps := selectionDeps()
	deps.Play = func(_ context.Context, s domain.SearchSong) error {
		played = append(played, s.ID)
		return nil
	}
	s := loadedDaily(deps)
	tt := ui.NewTester(ShellView(s), 1100, 900)
	tt.Frame()
	if !tt.HasText("多选") {
		t.Fatal("每日推荐页应有「多选」入口")
	}
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("点击多选失败: %v", err)
	}
	tt.Frame()
	if !s.selectionActiveFor(selectionScopeDaily) {
		t.Fatalf("应在每日推荐多选：active=%v scope=%v", s.sel.active, s.sel.scope)
	}
	clickRowPrefix(t, tt, "1. 晴天")
	tt.Frame()
	if len(played) != 0 {
		t.Fatalf("多选时点行不应播放，实际播放 %v", played)
	}
	if !s.isSelected(0) || s.selectionCount() != 1 {
		t.Fatalf("应选中第 1 首：count=%d", s.selectionCount())
	}
	if got := s.selectedSongs(); len(got) != 1 || got[0].ID != "d1" {
		t.Fatalf("已选歌曲=%v", got)
	}
	if !tt.HasText("收藏所选") || !tt.HasText("加入歌单") {
		t.Fatal("选中后应显示批量收藏/加入歌单")
	}
}

func TestTracksSelectionEntry(t *testing.T) {
	s := newTestShell(selectionDeps())
	s.beginTracks("榜单", "飙升榜", "每日更新")
	s.tracksRows = []SearchRow{
		{Title: "一", Artists: "歌手", Song: song("1", "一")},
		{Title: "二", Artists: "歌手", Song: song("2", "二")},
	}
	s.tracksState = stateLoaded
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("曲目详情页缺少多选入口: %v", err)
	}
	tt.Frame()
	if !s.selectionActiveFor(selectionScopeTracks) {
		t.Fatalf("应在曲目详情多选：scope=%v", s.sel.scope)
	}
	clickRowPrefix(t, tt, "1. 一")
	tt.Frame()
	if !s.isSelected(0) || s.selectionCount() != 1 {
		t.Fatalf("应选中第 1 首：count=%d", s.selectionCount())
	}
}

func TestRecentSelectionEntry(t *testing.T) {
	s := newTestShell(selectionDeps())
	s.page = pageRecent
	s.recentState = stateLoaded
	s.recentRows = []RecentPlayRow{
		recentRow("1", "晴天", time.Now(), true),
		recentRow("2", "夜曲", time.Now(), true),
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("最近播放页缺少多选入口: %v", err)
	}
	tt.Frame()
	if !s.selectionActiveFor(selectionScopeRecent) {
		t.Fatalf("应在最近播放多选：scope=%v", s.sel.scope)
	}
	clickRowPrefix(t, tt, "晴天  ·")
	tt.Frame()
	if !s.isSelected(0) || s.selectionCount() != 1 {
		t.Fatalf("应选中第 1 首：count=%d", s.selectionCount())
	}
	if rows := s.selectionRows(selectionScopeRecent); len(rows) != 2 {
		t.Fatalf("最近播放可多选行=%d, want 2", len(rows))
	}
}

func TestCloudHistorySelectionEntry(t *testing.T) {
	s := newTestShell(selectionDeps())
	s.page = pageRecent
	s.loggedIn = true
	s.recentTab = 1
	s.cloudHistoryState = stateLoaded
	s.cloudHistoryRows = []CloudHistoryItem{
		cloudItem("1", "晴天", 2, time.Now()),
		cloudItem("2", "夜曲", 1, time.Now()),
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("云端历史缺少多选入口: %v", err)
	}
	tt.Frame()
	if !s.selectionActiveFor(selectionScopeRecent) {
		t.Fatalf("应在云端历史多选：scope=%v", s.sel.scope)
	}
	clickRowPrefix(t, tt, "晴天  ·")
	tt.Frame()
	if got := s.selectedSongs(); len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("云端历史已选歌曲=%v", got)
	}
}

func TestArtistSongsSelectionEntry(t *testing.T) {
	s := newTestShell(selectionDeps())
	s.page = pageArtist
	s.artistID = 7
	s.artistName = "歌手"
	s.artistSongs.state = stateLoaded
	s.artistSongs.rows = []SearchRow{
		{Title: "晴天", Artists: "歌手", Song: song("1", "晴天")},
		{Title: "夜曲", Artists: "歌手", Song: song("2", "夜曲")},
	}
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("歌手热门歌曲缺少多选入口: %v", err)
	}
	tt.Frame()
	if !s.selectionActiveFor(selectionScopeArtistSongs) {
		t.Fatalf("应在歌手歌曲多选：scope=%v", s.sel.scope)
	}
	clickRowPrefix(t, tt, "1. 晴天")
	tt.Frame()
	if !s.isSelected(0) || s.selectionCount() != 1 {
		t.Fatalf("应选中第 1 首：count=%d", s.selectionCount())
	}
}
