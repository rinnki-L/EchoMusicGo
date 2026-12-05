package ui

import (
	"context"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// ---------------- 详情页三种排序 ----------------

// trackRow 造一条带指定歌手与收藏时间的详情行。
func trackRow(id, title, artist string, fileID, collectedAt uint64) PlaylistTrackRow {
	s := domain.SearchSong{SongSummary: domain.SongSummary{ID: id, Title: title}}
	if artist != "" {
		s.Artists = []domain.ArtistRef{{Name: artist}}
	}
	return PlaylistTrackRow{Row: rowOfSong(s), FileID: fileID, CollectedAt: collectedAt}
}

// sortDetail 构造一份已加载的自建歌单：曲名/歌手/收藏时间故意乱序。
func sortDetail(s *Shell) {
	s.page = pagePlaylist
	s.detailRow = PlaylistRow{CloudListID: 7, Title: "我的歌单", Kind: "owned", Revision: 5, SortIndex: 2}
	s.detailBase = []PlaylistTrackRow{
		trackRow("1", "长夜", "周杰伦", 101, 300),
		trackRow("2", "阿妹", "蔡依林", 102, 100),
		trackRow("3", "不散", "陈奕迅", 103, 200),
	}
	s.rebuildDetailRows()
	s.detailRevision = 9
	s.detailState = stateLoaded
	s.detailBusy = false
}

func detailTitles(s *Shell) []string {
	out := make([]string, len(s.detailTracks))
	for i, row := range s.detailTracks {
		out[i] = row.Title
	}
	return out
}

func TestDetailSortCollectedOrdersNewestFirst(t *testing.T) {
	s := newTestShell(ShellDeps{})
	sortDetail(s)
	s.setDetailSort(detailSortCollected)
	got := detailTitles(s)
	want := []string{"长夜", "不散", "阿妹"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("按收藏时间应新→旧: %v, want %v", got, want)
	}
	// file_id 与曲目同步重排，移出才指向正确的行。
	if fmt.Sprint(s.detailFiles) != fmt.Sprint([]uint64{101, 103, 102}) {
		t.Fatalf("file_id 未随排序重排: %v", s.detailFiles)
	}
}

func TestDetailSortTitleUsesChineseCollation(t *testing.T) {
	s := newTestShell(ShellDeps{})
	sortDetail(s)
	s.setDetailSort(detailSortTitle)
	// 拼音序：阿(a) < 不(bu) < 长(chang)。纯 codepoint 比较会把「不」排最前。
	got := detailTitles(s)
	want := []string{"阿妹", "不散", "长夜"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("按歌名应中文排序: %v, want %v", got, want)
	}
}

func TestDetailSortArtistGroupsByArtist(t *testing.T) {
	s := newTestShell(ShellDeps{})
	sortDetail(s)
	s.setDetailSort(detailSortArtist)
	got := detailTitles(s)
	// 蔡(cai) < 陈(chen) < 周(zhou)
	want := []string{"阿妹", "不散", "长夜"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("按歌手排序不符: %v, want %v", got, want)
	}
}

func TestDetailSortDefaultRestoresCloudOrder(t *testing.T) {
	s := newTestShell(ShellDeps{})
	sortDetail(s)
	s.setDetailSort(detailSortTitle)
	s.setDetailSort(detailSortDefault)
	got := detailTitles(s)
	want := []string{"长夜", "阿妹", "不散"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("切回默认顺序应还原云端顺序: %v, want %v", got, want)
	}
}

// 排序是纯视图重排：不发任何写请求。
func TestDetailSortDoesNotWriteToServer(t *testing.T) {
	var calls int
	s := newTestShell(ShellDeps{
		SortPlaylistTracks: func(context.Context, uint64, uint64, []uint64) error {
			calls++
			return nil
		},
	})
	sortDetail(s)
	s.setDetailSort(detailSortCollected)
	s.setDetailSort(detailSortTitle)
	if calls != 0 {
		t.Fatalf("视图排序不应提交排序写请求，实际 %d 次", calls)
	}
}

// 排序胶囊打开菜单，选中项打勾；点菜单项切换排序。
func TestPlaylistSortMenuSelectsMode(t *testing.T) {
	s := newTestShell(ShellDeps{})
	sortDetail(s)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("排序 · 默认顺序"); err != nil {
		t.Fatalf("点排序胶囊失败: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"✓ 默认顺序", "按收藏时间", "按歌名", "按歌手"} {
		if !tt.HasText(want) {
			t.Fatalf("排序菜单缺少 %q", want)
		}
	}
	if err := tt.Click("按歌名"); err != nil {
		t.Fatalf("点「按歌名」失败: %v", err)
	}
	tt.Frame()
	if s.detailSort != detailSortTitle {
		t.Fatalf("应切到按歌名，实际 %d", s.detailSort)
	}
	if !tt.HasText("排序 · 按歌名") {
		t.Fatal("排序胶囊应显示当前模式")
	}
}

// 非默认顺序时拖动排序不挂：屏幕顺序 ≠ 云端顺序，拖出来的曲序会让人误解。
func TestDetailSortDisablesDragReorder(t *testing.T) {
	s := newTestShell(ShellDeps{
		SortPlaylistTracks: func(context.Context, uint64, uint64, []uint64) error { return nil },
	})
	sortDetail(s)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if s.detailList.Reorder == nil {
		t.Fatal("默认顺序下应挂拖动排序")
	}
	s.setDetailSort(detailSortTitle)
	tt.Frame()
	if s.detailList.Reorder != nil {
		t.Fatal("视图排序下不应挂拖动排序")
	}
	if s.detailList.Key != nil {
		t.Fatal("视图排序下不应保留 Key（会按旧下标定位）")
	}
}

// 视图排序下仍可「移出」：detailFiles 已与显示顺序对齐，按屏幕行下标取 file_id。
func TestDetailSortKeepsRemoveAction(t *testing.T) {
	s := newTestShell(ShellDeps{
		RemovePlaylistTracks: func(context.Context, uint64, []uint64) error { return nil },
		SortPlaylistTracks:   func(context.Context, uint64, uint64, []uint64) error { return nil },
	})
	sortDetail(s)
	s.setDetailSort(detailSortTitle)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("移出") {
		t.Fatal("视图排序下仍应保留「移出」")
	}
}

// 头部（封面/标题/动作）是虚拟列表的第 0 行：下滑后离开视口，把屏幕让给曲目。
func TestPlaylistHeaderScrollsAway(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pagePlaylist
	s.detailRow = PlaylistRow{CloudListID: 7, Title: "长歌单", Kind: "owned"}
	s.detailState = stateLoaded
	s.detailBase = make([]PlaylistTrackRow, 200)
	for i := range s.detailBase {
		s.detailBase[i] = trackRow(fmt.Sprintf("%d", i+1), fmt.Sprintf("歌曲%d", i+1), "歌手", uint64(1000+i), 0)
	}
	s.rebuildDetailRows()
	tt := ui.NewTester(ShellView(s), 1100, 720)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if !tt.HasText("长歌单") {
		t.Fatal("顶部应显示歌单标题")
	}
	s.detailList.ScrollTo(60, ui.Start)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if tt.HasText("长歌单") {
		t.Fatal("下滑后头部封面应随滚动离开视口")
	}
	if !tt.HasText("61. 歌曲61  ·  歌手") {
		t.Fatal("下滑后应显示更靠后的曲目行")
	}
}

// ---------------- 收藏歌单曲目 ----------------

func TestCollectedPlaylistUsesPublicTracks(t *testing.T) {
	var gotGID string
	updates := make(chan func(), 8)
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { updates <- fn },
		CollectedPlaylistTracks: func(_ context.Context, gid string) ([]PlaylistTrackRow, error) {
			gotGID = gid
			return []PlaylistTrackRow{
				trackRow("501", "收藏一", "歌手", 0, 200),
				trackRow("502", "收藏二", "歌手", 0, 100),
			}, nil
		},
	})
	row := PlaylistRow{
		CloudListID: 11, Title: "阿珏酱的歌单", Kind: "collected",
		GlobalID: "collection_3_479969254_11_0", CreatorGlobalID: "collection_3_25230245_24_0",
	}
	gen := s.beginPlaylist(row)
	s.loadPlaylistTracks(gen, row)
	pumpUpdates(t, updates, func() bool { return s.detailState == stateLoaded })
	if gotGID != "collection_3_25230245_24_0" {
		t.Fatalf("收藏歌单应优先用 creator_global_id，实际 %q", gotGID)
	}
	if len(s.detailTracks) != 2 {
		t.Fatalf("收藏歌单应读到 2 首，实际 %d", len(s.detailTracks))
	}
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("1. 收藏一  ·  歌手") {
		t.Fatal("收藏歌单应显示曲目")
	}
	if tt.HasText("移出") || tt.HasText("重命名") {
		t.Fatal("收藏歌单仍应只读")
	}
}

func TestCollectedPlaylistFallsBackToGlobalID(t *testing.T) {
	var gotGID string
	updates := make(chan func(), 8)
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { updates <- fn },
		CollectedPlaylistTracks: func(_ context.Context, gid string) ([]PlaylistTrackRow, error) {
			gotGID = gid
			return nil, nil
		},
	})
	row := PlaylistRow{
		CloudListID: 12, Title: "无 creator gid", Kind: "collected",
		GlobalID: "collection_3_1_12_0",
	}
	gen := s.beginPlaylist(row)
	s.loadPlaylistTracks(gen, row)
	pumpUpdates(t, updates, func() bool { return s.detailState == stateEmpty })
	if gotGID != "collection_3_1_12_0" {
		t.Fatalf("creator_global_id 为空时应回落 global_id，实际 %q", gotGID)
	}
}

func TestCollectedPlaylistEmptyStateText(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pagePlaylist
	s.detailRow = PlaylistRow{CloudListID: 11, Title: "收藏", Kind: "collected"}
	s.detailState = stateEmpty
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if tt.HasText("服务端对该类歌单只返回 0 首") {
		t.Fatal("收藏歌单已改走公开端点，不应再显示「服务端只返回 0 首」的旧文案")
	}
	if !tt.HasText("可能已被作者删除或设为私密") {
		t.Fatal("收藏歌单空态应说明可能原因")
	}
}

// 服务层契约：公开曲目端点带回 collected_at_seconds，供按收藏时间排序。
func TestPlaylistTrackEntryCarriesCollectedAt(t *testing.T) {
	got := NewPlaylistTrackRowAt(domain.SongSummary{ID: "9", Title: "歌"}, 88, 1700000000)
	if got.CollectedAt != 1700000000 || got.FileID != 88 {
		t.Fatalf("详情行应带收藏时间: %+v", got)
	}
}
