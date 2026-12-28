package ui

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func purchasedSong(id, title string) domain.SearchSong {
	return domain.SearchSong{SongSummary: domain.SongSummary{
		ID: id, Hash: "0123456789abcdef0123456789abcdef", Title: title,
		Artists: []domain.ArtistRef{{Name: "歌手"}},
	}}
}

func TestPurchasedPageStates(t *testing.T) {
	// loading 单曲
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pagePurchased
	s.purchased.purSongState = stateLoading
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("已购单曲加载中") {
		t.Fatal("loading 态未显示加载提示")
	}

	// 空单曲
	s = newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pagePurchased
	s.purchased.purSongState = stateEmpty
	tt = ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("还没有已购单曲") {
		t.Fatal("空态文案缺少说明")
	}

	// 未登录
	s = newTestShell(ShellDeps{})
	s.page = pagePurchased
	tt = ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("未登录") {
		t.Fatal("未登录应给登录引导")
	}

	// 未接入
	s = newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pagePurchased
	s.loadPurchasedSongs(1)
	if s.purchased.purSongState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", s.purchased.purSongState)
	}
}

func TestPurchasedSongsPlayAllAndSelect(t *testing.T) {
	s := newTestShell(ShellDeps{Queue: newLocalQueue()})
	s.loggedIn = true
	s.page = pagePurchased
	s.purchased.purSongState = stateLoaded
	s.purchased.purSongRows = mapRows([]domain.SearchSong{purchasedSong("1", "晴天"), purchasedSong("2", "七里香")})
	tt := ui.NewTester(ShellView(s), 1000, 720)
	tt.Frame()
	if !tt.HasText("播放全部") || !tt.HasText("多选") {
		t.Fatal("加载后应有播放全部/多选")
	}
	if !tt.HasText("晴天") {
		t.Fatal("未显示已购单曲行")
	}
	if err := tt.Click("播放全部"); err != nil {
		t.Fatalf("点击播放全部失败: %v", err)
	}
	tt.Frame()
	if s.queue.Len() != 2 {
		t.Fatalf("播放全部后队列=%d, want 2", s.queue.Len())
	}

	if !s.beginSelection(selectionScopePurchased) {
		t.Fatal("应能进入已购多选")
	}
	if !s.selectionActiveFor(selectionScopePurchased) {
		t.Fatal("多选范围应为 purchased")
	}
	s.toggleSelection(0, 2)
	if s.selectionCount() != 1 {
		t.Fatalf("选中数=%d, want 1", s.selectionCount())
	}
}

func TestPurchasedAlbumsGrid(t *testing.T) {
	albumID := uint64(7)
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pagePurchased
	s.purchased.purTab = 1
	s.purchased.purAlbumState = stateLoaded
	s.purchased.purAlbumRows = []domain.AlbumSummary{{ID: &albumID, Title: "叶惠美", CoverURL: ""}}
	tt := ui.NewTester(ShellView(s), 1000, 720)
	tt.Frame()
	if !tt.HasText("叶惠美") {
		t.Fatal("未显示已购专辑卡")
	}
}

func TestOpenPurchasedLoadsBoth(t *testing.T) {
	var songs, albums atomic.Int32
	s := newTestShell(ShellDeps{
		PurchasedSongs: func(ctx context.Context, page, pageSize uint32) (*domain.Page[domain.SearchSong], error) {
			songs.Add(1)
			return &domain.Page[domain.SearchSong]{Items: []domain.SearchSong{purchasedSong("1", "晴天")}}, nil
		},
		PurchasedAlbums: func(ctx context.Context, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error) {
			albums.Add(1)
			return &domain.Page[domain.AlbumSummary]{}, nil
		},
	})
	s.loggedIn = true
	s.openPurchased()
	if s.page != pagePurchased {
		t.Fatalf("openPurchased 未切到已购页")
	}
	deadline := time.Now().Add(2 * time.Second)
	for (songs.Load() == 0 || albums.Load() == 0) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if songs.Load() == 0 || albums.Load() == 0 {
		t.Fatal("openPurchased 应同时拉取单曲与专辑")
	}
	// 只应发一轮：navigate 内的 ensurePurchased 与 openPurchased 不能各拉一次。
	time.Sleep(30 * time.Millisecond) // 给潜在的重复请求留出窗口
	if songs.Load() != 1 || albums.Load() != 1 {
		t.Fatalf("请求次数 songs=%d albums=%d, want 1/1", songs.Load(), albums.Load())
	}
}
