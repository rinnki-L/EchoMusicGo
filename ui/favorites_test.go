package ui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func favSong(id, title string) domain.SearchSong {
	return domain.SearchSong{SongSummary: domain.SongSummary{
		ID:      id,
		Title:   title,
		Artists: []domain.ArtistRef{{Name: "歌手"}},
	}}
}

func TestFavoritesPageStates(t *testing.T) {
	// loading
	loading := newTestShell(ShellDeps{})
	loading.page = pageFavorites
	loading.favState = stateLoading
	tt := ui.NewTester(ShellView(loading), 900, 600)
	tt.Frame()
	if !tt.HasText("我喜爱的音乐加载中") {
		t.Fatal("loading 态未显示加载提示")
	}

	// empty
	empty := newTestShell(ShellDeps{})
	empty.page = pageFavorites
	empty.favState = stateEmpty
	tt = ui.NewTester(ShellView(empty), 900, 600)
	tt.Frame()
	if !tt.HasText("还没有收藏的歌曲") {
		t.Fatal("空态文案缺少原因/下一步")
	}

	// error
	errored := newTestShell(ShellDeps{})
	errored.page = pageFavorites
	errored.favState = stateError
	errored.favErr = "网络连接失败"
	tt = ui.NewTester(ShellView(errored), 900, 600)
	tt.Frame()
	if !tt.HasText("加载失败") || !tt.HasText("网络连接失败") {
		t.Fatal("error 态未显示简要原因")
	}

	// unavailable
	unavail := newTestShell(ShellDeps{})
	unavail.page = pageFavorites
	unavail.loggedIn = true
	unavail.loadFavorites() // FavoriteTracks 为 nil
	if unavail.favState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", unavail.favState)
	}
	tt = ui.NewTester(ShellView(unavail), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入我喜爱的音乐服务") {
		t.Fatal("unavailable 态未提示未接入")
	}
}

func TestFavoritesPageShowsRowsAndPlayAll(t *testing.T) {
	s := newTestShell(ShellDeps{Queue: newLocalQueue()})
	s.page = pageFavorites
	s.favState = stateLoaded
	s.favTracks = mapRows([]domain.SearchSong{favSong("1", "晴天"), favSong("2", "七里香")})
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("播放全部") || !tt.HasText("多选") {
		t.Fatal("加载后应有「播放全部」与「多选」")
	}
	if !tt.HasText("晴天") || !tt.HasText("七里香") {
		t.Fatal("未显示收藏曲目行")
	}

	if err := tt.Click("播放全部"); err != nil {
		t.Fatalf("点击播放全部失败: %v", err)
	}
	tt.Frame()
	if s.queue.Len() != 2 {
		t.Fatalf("播放全部后队列 len=%d, want 2", s.queue.Len())
	}
}

func TestFavoritesSelectionScope(t *testing.T) {
	s := newTestShell(ShellDeps{Queue: newLocalQueue()})
	s.page = pageFavorites
	s.favState = stateLoaded
	s.favTracks = mapRows([]domain.SearchSong{favSong("1", "晴天")})
	if !s.beginSelection(selectionScopeFavorites) {
		t.Fatal("有曲目时应能进入多选")
	}
	if !s.selectionActiveFor(selectionScopeFavorites) {
		t.Fatal("多选范围应为 favorites")
	}
	s.toggleSelection(0, 1)
	if got := s.selectionCount(); got != 1 {
		t.Fatalf("选中数=%d, want 1", got)
	}
}

// 在「我喜爱的音乐」页取消收藏成功后应重新读取该页（列表同步）。
func TestFavoritesUnfavoriteReloadsOnFavoritesPage(t *testing.T) {
	var loads int32
	s := newTestShell(ShellDeps{
		Queue: newLocalQueue(),
		FavoriteTracks: func(ctx context.Context) ([]domain.SearchSong, error) {
			atomic.AddInt32(&loads, 1)
			return []domain.SearchSong{favSong("1", "晴天")}, nil
		},
	})
	s.page = pageFavorites
	s.favState = stateLoaded
	s.loggedIn = true
	s.favTracks = mapRows([]domain.SearchSong{favSong("1", "晴天")})
	// 直接调用 applySelectionWrite 模拟一次成功的取消收藏。
	s.applySelectionWrite("取消收藏", 1, 1, nil)
	// loadFavorites 会异步发起一次读取；等待其调用一次。
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&loads) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if atomic.LoadInt32(&loads) == 0 {
		t.Fatal("在收藏页写操作成功后应触发重新读取")
	}
}

func TestFavoritesApplyError(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.favGen = 1
	s.applyFavorites(1, nil, errors.New("boom"))
	if s.favState != stateError {
		t.Fatalf("错误应进入 error 态，实际 %v", s.favState)
	}
	s.favGen = 2
	s.applyFavorites(2, nil, nil)
	if s.favState != stateEmpty {
		t.Fatalf("空结果应进入空态，实际 %v", s.favState)
	}
}

func TestFavoritesFollowingSplitsSingersUsers(t *testing.T) {
	artistID := uint64(5)
	s := newTestShell(ShellDeps{})
	s.favFollowGen = 1
	s.applyFavoritesFollowing(1, []FollowUserRow{
		{Key: "artist:5", ArtistID: artistID, Nickname: "歌手A", Singer: true},
		{Key: "user:9", UserID: 9, Nickname: "用户B"},
	}, nil)
	if len(s.favSingers) != 1 || len(s.favUsers) != 1 {
		t.Fatalf("拆分错误 singers=%d users=%d", len(s.favSingers), len(s.favUsers))
	}
	if s.favFollowState != stateLoaded {
		t.Fatalf("state=%v", s.favFollowState)
	}
}

func TestFavoritesTabsRenderAndAlbumUnsupported(t *testing.T) {
	// 歌手页签
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageFavorites
	s.favTab = 1
	s.favFollowState = stateLoaded
	s.favSingers = []FollowUserRow{{Key: "artist:5", ArtistID: 5, Nickname: "周杰伦", Singer: true}}
	tt := ui.NewTester(ShellView(s), 1000, 720)
	tt.Frame()
	if !tt.HasText("周杰伦") {
		t.Fatal("歌手页签未显示关注歌手")
	}

	// 专辑页签：诚实标注不支持
	s2 := newTestShell(ShellDeps{})
	s2.loggedIn = true
	s2.page = pageFavorites
	s2.favTab = 3
	tt2 := ui.NewTester(ShellView(s2), 1000, 720)
	tt2.Frame()
	if !tt2.HasText("暂不支持查看收藏专辑") {
		t.Fatal("专辑页签应诚实标注不支持")
	}

	// 视频页签
	s3 := newTestShell(ShellDeps{})
	s3.loggedIn = true
	s3.page = pageFavorites
	s3.favTab = 4
	s3.favVideoState = stateLoaded
	s3.favVideos = []FavoriteVideoRow{{ID: 7, Title: "MV一", Artist: "歌手A"}}
	tt3 := ui.NewTester(ShellView(s3), 1000, 720)
	tt3.Frame()
	if !tt3.HasText("MV一") {
		t.Fatal("视频页签未显示收藏视频")
	}
}
