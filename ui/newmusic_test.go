package ui

// 发现页「新歌」「新碟」两个区块的状态机与帧测试（ui.NewTester，无窗口、无网络）。
//
// 后台回调经 deps.Update 收进测试线程执行：直接执行会让 goroutine 与测试
// 线程同时读写 Shell 字段，-race 下必报（LESSON.md §五）。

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

func newAlbumCard(id uint64, title, creator string) NewAlbumCardRow {
	count := uint64(12)
	return NewAlbumCardRow{
		AlbumID: id, Title: title, Creator: creator,
		CoverURL: "", SongCount: &count, PublishedAt: "2026-11-30",
	}
}

// newAlbumRegionsOf 造四个地区分组，只有 chn 有卡片。
func newAlbumRegionsOf(cards ...NewAlbumCardRow) []NewAlbumRegionRow {
	return []NewAlbumRegionRow{
		{Key: "chn", Cards: cards},
		{Key: "eur", Cards: []NewAlbumCardRow{}},
		{Key: "jpn", Cards: []NewAlbumCardRow{}},
		{Key: "kor", Cards: []NewAlbumCardRow{}},
	}
}

// loadDiscover 把发现页置成「已加载过」的稳定态，避免测试里触发首帧拉取。
func loadDiscover(s *Shell) {
	s.discoveryStarted = true
	s.rankState = stateEmpty
	s.dailyState = stateEmpty
	s.topState = stateEmpty
}

// ---------------- 新歌 ----------------

func TestNewSongsStatesAndPlay(t *testing.T) {
	q := newLocalQueue()
	up := newUpdates()
	s := newTestShell(ShellDeps{Queue: q, Update: up.send,
		TopNewSongs: func(ctx context.Context) ([]domain.SearchSong, error) {
			return []domain.SearchSong{song("1", "新歌一"), song("2", "新歌二")}, nil
		},
	})
	loadDiscover(s)

	s.loadNewSongs()
	if s.newSongState != stateLoading {
		t.Fatalf("state=%v, want loading", s.newSongState)
	}
	up.flush(t, 1)
	if s.newSongState != stateLoaded || len(s.newSongs) != 2 || s.newSongs[1].Title != "新歌二" {
		t.Fatalf("loaded: state=%v rows=%+v", s.newSongState, s.newSongs)
	}

	// 「新歌」现在位于发现页靠下，窗口需够高才能点到卡片。
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("新歌") {
		t.Fatal("缺少「新歌」区块标题")
	}
	if err := tt.Click("新歌二"); err != nil {
		t.Fatalf("点击新歌行失败: %v", err)
	}
	tt.Frame()
	if q.Len() != 2 || q.Index() != 1 || s.nowPlaying.ID != "2" {
		t.Fatalf("点新歌后 queue len=%d idx=%d now=%q", q.Len(), q.Index(), s.nowPlaying.ID)
	}
}

func TestNewSongsEmptyAndError(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		TopNewSongs: func(ctx context.Context) ([]domain.SearchSong, error) { return nil, nil },
	})
	loadDiscover(s)
	s.loadNewSongs()
	up.flush(t, 1)
	if s.newSongState != stateEmpty {
		t.Fatalf("state=%v, want empty", s.newSongState)
	}
	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if !tt.HasText("新歌列表为空") {
		t.Fatal("空态未渲染原因与下一步")
	}

	up = newUpdates()
	s = newTestShell(ShellDeps{Update: up.send,
		TopNewSongs: func(ctx context.Context) ([]domain.SearchSong, error) {
			return nil, errors.New("timeout\nstack trace")
		},
	})
	loadDiscover(s)
	s.loadNewSongs()
	up.flush(t, 1)
	if s.newSongState != stateError {
		t.Fatalf("state=%v, want error", s.newSongState)
	}
	if strings.Contains(s.newSongErr, "stack trace") {
		t.Fatalf("错误文案泄露堆栈: %q", s.newSongErr)
	}
	tt = ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if !tt.HasText("加载失败") || tt.HasText("待接入") {
		t.Fatal("错误态文案不符")
	}
}

func TestNewSongsUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	loadDiscover(s)
	s.loadNewSongs()
	if s.newSongState != stateUnavailable {
		t.Fatalf("state=%v, want unavailable", s.newSongState)
	}
	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if !tt.HasText("未接入新歌服务") {
		t.Fatal("未接入时未渲染原因")
	}
}

// ---------------- 新碟 ----------------

func TestNewAlbumsStatesRegionsAndOpen(t *testing.T) {
	up := newUpdates()
	var opened uint64
	s := newTestShell(ShellDeps{
		Update: up.send,
		TopNewAlbums: func(ctx context.Context) ([]NewAlbumRegionRow, error) {
			return newAlbumRegionsOf(newAlbumCard(7, "华语新碟", "歌手甲")), nil
		},
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) {
			opened = id
			return albumInfoOf(id, "华语新碟"), nil
		},
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf([]domain.SearchSong{song("1", "专辑曲")}, 1, 1, 30), nil
		},
	})
	loadDiscover(s)

	s.loadNewAlbums()
	if s.newAlbumState != stateLoading {
		t.Fatalf("state=%v, want loading", s.newAlbumState)
	}
	up.flush(t, 1)
	if s.newAlbumState != stateLoaded || len(s.newAlbumRegions) != 4 {
		t.Fatalf("loaded: state=%v regions=%d", s.newAlbumState, len(s.newAlbumRegions))
	}

	// 「新碟」现在位于发现页靠下，窗口需够高才能点到卡片。
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("新碟") || !tt.HasText("华语新碟") {
		t.Fatal("新碟区块未渲染标题与卡片")
	}
	if !tt.HasText("全部") || !tt.HasText("华语") || !tt.HasText("韩国") {
		t.Fatal("地区选择器未渲染")
	}

	// 点卡片进入专辑详情页。
	if err := tt.Click("华语新碟"); err != nil {
		t.Fatalf("点击新碟卡失败: %v", err)
	}
	tt.Frame()
	if s.page != pageAlbum || s.albumID != 7 {
		t.Fatalf("点新碟后 page=%v albumID=%d", s.page, s.albumID)
	}
	up.flush(t, 2) // 详情 + 曲目
	if opened != 7 {
		t.Fatalf("专辑详情请求 ID=%d, want 7", opened)
	}
}

func TestNewAlbumsRegionFilterLocal(t *testing.T) {
	s := newTestShell(ShellDeps{})
	loadDiscover(s)
	s.newAlbumRegions = []NewAlbumRegionRow{
		{Key: "chn", Cards: []NewAlbumCardRow{newAlbumCard(1, "华语碟", "甲")}},
		{Key: "eur", Cards: []NewAlbumCardRow{newAlbumCard(2, "欧美碟", "乙")}},
		{Key: "jpn", Cards: []NewAlbumCardRow{}},
		{Key: "kor", Cards: []NewAlbumCardRow{}},
	}
	s.newAlbumState = stateLoaded

	// 全部：按地区顺序拼接。
	if cards := s.newAlbumVisibleCards(); len(cards) != 2 || cards[0].Title != "华语碟" {
		t.Fatalf("全部地区卡片=%+v", cards)
	}
	// 单地区（下标 = 地区序号 + 1）。
	s.newAlbumRegion = 2
	if cards := s.newAlbumVisibleCards(); len(cards) != 1 || cards[0].Title != "欧美碟" {
		t.Fatalf("欧美地区卡片=%+v", cards)
	}
	// 空地区。
	s.newAlbumRegion = 3
	if cards := s.newAlbumVisibleCards(); len(cards) != 0 {
		t.Fatalf("日本地区应为空，实际 %+v", cards)
	}

	// 空地区在界面上给可执行的下一步，不是一片空白。
	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if !tt.HasText("这个地区暂时没有新碟") {
		t.Fatal("空地区未渲染提示")
	}
}

func TestNewAlbumsEmptyAndError(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		TopNewAlbums: func(ctx context.Context) ([]NewAlbumRegionRow, error) { return nil, nil },
	})
	loadDiscover(s)
	s.loadNewAlbums()
	up.flush(t, 1)
	if s.newAlbumState != stateEmpty {
		t.Fatalf("state=%v, want empty", s.newAlbumState)
	}
	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if !tt.HasText("新碟列表为空") {
		t.Fatal("空态未渲染原因与下一步")
	}

	up = newUpdates()
	s = newTestShell(ShellDeps{Update: up.send,
		TopNewAlbums: func(ctx context.Context) ([]NewAlbumRegionRow, error) {
			return nil, errors.New("connection reset\nstack")
		},
	})
	loadDiscover(s)
	s.loadNewAlbums()
	up.flush(t, 1)
	if s.newAlbumState != stateError || strings.Contains(s.newAlbumErr, "stack") {
		t.Fatalf("错误态不符: state=%v err=%q", s.newAlbumState, s.newAlbumErr)
	}
}

func TestNewAlbumsUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	loadDiscover(s)
	s.loadNewAlbums()
	if s.newAlbumState != stateUnavailable {
		t.Fatalf("state=%v, want unavailable", s.newAlbumState)
	}
	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if !tt.HasText("未接入新碟服务") {
		t.Fatal("未接入时未渲染原因")
	}
}

// 新碟卡片 ID 无效：只提示，不进详情页。
func TestNewAlbumsSkipsInvalidID(t *testing.T) {
	s := newTestShell(ShellDeps{})
	loadDiscover(s)
	s.newAlbumState = stateLoaded
	s.newAlbumRegions = newAlbumRegionsOf(NewAlbumCardRow{AlbumID: 0, Title: "无 ID 的碟"})

	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if err := tt.Click("无 ID 的碟"); err != nil {
		t.Fatalf("点击新碟卡失败: %v", err)
	}
	tt.Frame()
	if s.page != pageDiscover {
		t.Fatalf("无效 ID 不应切页，page=%v", s.page)
	}
	if !strings.Contains(s.notice, "专辑") || strings.Contains(s.notice, "待接入") {
		t.Fatalf("提示文案不符: %q", s.notice)
	}
}

// ---------------- 独立性 / 刷新 ----------------

// 一个区块失败不影响另一个：新歌报错时新碟照常显示，反之亦然。
func TestDiscoverBlocksFailIndependently(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		TopNewSongs: func(ctx context.Context) ([]domain.SearchSong, error) {
			return nil, errors.New("boom")
		},
		TopNewAlbums: func(ctx context.Context) ([]NewAlbumRegionRow, error) {
			return newAlbumRegionsOf(newAlbumCard(7, "华语新碟", "歌手甲")), nil
		},
		Ranks: func(ctx context.Context) ([]rankcatalog.Rank, error) {
			return []rankcatalog.Rank{rankOf(1, "飙升榜")}, nil
		},
	})
	loadDiscover(s)
	s.loadNewSongs()
	s.loadNewAlbums()
	up.flush(t, 2)

	if s.newSongState != stateError {
		t.Fatalf("新歌 state=%v, want error", s.newSongState)
	}
	if s.newAlbumState != stateLoaded {
		t.Fatalf("新碟应不受影响，state=%v", s.newAlbumState)
	}

	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if !tt.HasText("新歌加载失败") && !tt.HasText("加载失败") {
		t.Fatal("新歌错误态未渲染")
	}
	if !tt.HasText("华语新碟") {
		t.Fatal("新碟应照常渲染")
	}
}

// 「刷新」一次刷新全部五个区块（含新增的两个）。
func TestDiscoverRefreshReloadsAllBlocks(t *testing.T) {
	up := newUpdates()
	var ranks, daily, top, newSongs, newAlbums int
	s := newTestShell(ShellDeps{
		Update: up.send,
		Ranks: func(ctx context.Context) ([]rankcatalog.Rank, error) {
			ranks++
			return []rankcatalog.Rank{rankOf(1, "飙升榜")}, nil
		},
		DailyRecommend: func(ctx context.Context) ([]domain.SearchSong, error) {
			daily++
			return []domain.SearchSong{song("1", "每日")}, nil
		},
		TopPlaylists: func(ctx context.Context) ([]playlistcard.PlaylistCard, error) {
			top++
			return []playlistcard.PlaylistCard{cardOf("g-1", "推荐歌单")}, nil
		},
		TopNewSongs: func(ctx context.Context) ([]domain.SearchSong, error) {
			newSongs++
			return []domain.SearchSong{song("2", "新歌")}, nil
		},
		TopNewAlbums: func(ctx context.Context) ([]NewAlbumRegionRow, error) {
			newAlbums++
			return newAlbumRegionsOf(newAlbumCard(7, "华语新碟", "歌手甲")), nil
		},
	})
	loadDiscover(s)
	s.loggedIn = true // 每日推荐需要登录

	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("点击刷新失败: %v", err)
	}
	up.flush(t, 5)
	if ranks != 1 || daily != 1 || top != 1 || newSongs != 1 || newAlbums != 1 {
		t.Fatalf("刷新未覆盖全部区块: ranks=%d daily=%d top=%d newSongs=%d newAlbums=%d",
			ranks, daily, top, newSongs, newAlbums)
	}
}

// 返回发现页不重拉：discoveryStarted 守住五个区块（含新增两个）。
func TestDiscoverBackDoesNotReloadNewBlocks(t *testing.T) {
	up := newUpdates()
	var newSongs, newAlbums int
	s := newTestShell(ShellDeps{
		Update: up.send,
		TopNewSongs: func(ctx context.Context) ([]domain.SearchSong, error) {
			newSongs++
			return []domain.SearchSong{song("1", "新歌")}, nil
		},
		TopNewAlbums: func(ctx context.Context) ([]NewAlbumRegionRow, error) {
			newAlbums++
			return newAlbumRegionsOf(), nil
		},
	})
	s.ensureDiscovery()
	up.flush(t, 2)
	if newSongs != 1 || newAlbums != 1 {
		t.Fatalf("首次进入应各拉一次: newSongs=%d newAlbums=%d", newSongs, newAlbums)
	}

	s.navigate(pageSearch)
	s.navigate(pageDiscover)
	if newSongs != 1 || newAlbums != 1 {
		t.Fatalf("返回发现页不应重拉: newSongs=%d newAlbums=%d", newSongs, newAlbums)
	}
}
