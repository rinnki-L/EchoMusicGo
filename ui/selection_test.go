package ui

// 列表多选 / 批量操作 / 拖拽排序的帧级测试（fake 依赖，不碰网络）。
//
// 覆盖：进入/退出多选、单选切换、全选/取消全选、已选计数、批量收藏的
// 歌曲集合与行序、失败保留选择态、加入歌单/批量移出/加入队列、拖拽提交顺序。

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func selectionSearchShell(deps ShellDeps, n int) *Shell {
	s := newTestShell(deps)
	s.page = pageSearch
	s.query = "测试"
	s.searchKeyword = "测试"
	s.searchStarted = true
	s.searchCommitted = true
	s.searchState = stateLoaded
	s.searchStatus = ""
	s.results = make([]SearchRow, n)
	for i := 0; i < n; i++ {
		s.results[i] = rowOfSong(song(itoa(101+i), "第"+itoa(i+1)+"首"))
	}
	return s
}

func TestSearchSelectionStateMachine(t *testing.T) {
	s := selectionSearchShell(ShellDeps{}, 3)
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()

	if !tt.HasText("多选") {
		t.Fatal("搜索结果头应显示「多选」入口")
	}
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("点击多选失败: %v", err)
	}
	tt.Frame()
	if !s.sel.active || s.sel.scope != selectionScopeSearch {
		t.Fatalf("应进入搜索列表多选：active=%v scope=%v", s.sel.active, s.sel.scope)
	}
	if !tt.HasText("已选 0 首") {
		t.Fatal("刚进入多选应显示「已选 0 首」")
	}

	if err := tt.Click("第1首"); err != nil {
		t.Fatalf("点击第 1 行失败: %v", err)
	}
	tt.Frame()
	if !s.isSelected(0) || s.selectionCount() != 1 || !tt.HasText("已选 1 首") {
		t.Fatalf("点第 1 行应选中 1 首：count=%d", s.selectionCount())
	}
	if err := tt.Click("第1首"); err != nil {
		t.Fatalf("再次点击第 1 行失败: %v", err)
	}
	tt.Frame()
	if s.isSelected(0) || s.selectionCount() != 0 {
		t.Fatal("再次点击同一行应取消选中")
	}

	if err := tt.Click("全选"); err != nil {
		t.Fatalf("点击全选失败: %v", err)
	}
	tt.Frame()
	if s.selectionCount() != 3 || !s.selectedAll(3) {
		t.Fatalf("全选后应有 3 首，实际 %d", s.selectionCount())
	}
	if !tt.HasText("已选 3 首") || !tt.HasText("取消全选") {
		t.Fatal("全选后应显示 3 首与「取消全选」")
	}
	if err := tt.Click("取消全选"); err != nil {
		t.Fatalf("点击取消全选失败: %v", err)
	}
	tt.Frame()
	if s.selectionCount() != 0 {
		t.Fatalf("取消全选后应为 0，实际 %d", s.selectionCount())
	}

	if err := tt.Click("第3首"); err != nil {
		t.Fatalf("点击第 3 行失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("退出多选"); err != nil {
		t.Fatalf("点击退出多选失败: %v", err)
	}
	tt.Frame()
	if s.sel.active || tt.HasText("已选") {
		t.Fatal("退出多选后应清空状态与操作条")
	}
}

func TestPlaylistSelectionHidesRowButtons(t *testing.T) {
	s := newTestShell(ShellDeps{
		RemovePlaylistTracks: func(context.Context, uint64, []uint64) error { return nil },
		SortPlaylistTracks:   func(context.Context, uint64, uint64, []uint64) error { return nil },
	})
	ownedDetail(s, 101, 102, 103)
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("移出") || !tt.HasText("下移") {
		t.Fatal("非多选时应保留行级「移出/下移」按钮")
	}
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("点击多选失败: %v", err)
	}
	tt.Frame()
	if s.sel.scope != selectionScopePlaylist {
		t.Fatalf("应在歌单列表多选，scope=%v", s.sel.scope)
	}
	if tt.HasText("移出") || tt.HasText("下移") {
		t.Fatal("多选时行级按钮应让位给批量操作条")
	}
	line := "1. 第1首  ·  歌手"
	if err := tt.Click(line); err != nil {
		t.Fatalf("点击歌单行失败: %v", err)
	}
	tt.Frame()
	if !s.isSelected(0) || !tt.HasText("已选 1 首") {
		t.Fatal("多选时点歌单行应切换选中而不是播放")
	}
	if s.page != pagePlaylist {
		t.Fatal("多选点行不应切页")
	}
}

func TestSelectionBatchFavoriteOrderAndConfirm(t *testing.T) {
	updates := make(chan func(), 64)
	var gotIDs []string
	var gotLiked bool
	var calls int32
	s := selectionSearchShell(ShellDeps{
		Update: func(fn func()) { updates <- fn },
		SetFavoriteBatch: func(_ context.Context, songs []domain.SearchSong, liked bool) (int, error) {
			atomic.AddInt32(&calls, 1)
			gotLiked = liked
			gotIDs = gotIDs[:0]
			for _, song := range songs {
				gotIDs = append(gotIDs, song.ID)
			}
			return len(songs), nil
		},
	}, 3)
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()

	if err := tt.Click("多选"); err != nil {
		t.Fatalf("进入多选失败: %v", err)
	}
	tt.Frame()
	// 故意反序点击：批量调用必须按用户看到的行序提交。
	if err := tt.Click("第3首"); err != nil {
		t.Fatalf("点击第 3 行失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("第1首"); err != nil {
		t.Fatalf("点击第 1 行失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("收藏所选"); err != nil {
		t.Fatalf("点击收藏所选失败: %v", err)
	}
	tt.Frame()
	if s.sel.dialog != selectionDialogFavorite {
		t.Fatal("收藏所选应先弹二次确认")
	}
	if err := tt.Click("确认收藏"); err != nil {
		t.Fatalf("点击确认收藏失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.sel.busy && !s.sel.active
	})
	want := []string{"101", "103"}
	if len(gotIDs) != len(want) || gotIDs[0] != want[0] || gotIDs[1] != want[1] {
		t.Fatalf("批量收藏歌曲顺序不符: %v, want %v", gotIDs, want)
	}
	if !gotLiked {
		t.Fatal("「收藏所选」应提交 liked=true")
	}
	if !strings.Contains(s.notice, "已收藏 2 首") {
		t.Fatalf("成功提示不符: %q", s.notice)
	}
}

func TestSelectionBatchFailureKeepsSelection(t *testing.T) {
	updates := make(chan func(), 64)
	var calls int32
	s := selectionSearchShell(ShellDeps{
		Update: func(fn func()) { updates <- fn },
		SetFavoriteBatch: func(context.Context, []domain.SearchSong, bool) (int, error) {
			atomic.AddInt32(&calls, 1)
			return 0, errors.New("服务端拒绝")
		},
	}, 3)
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	_ = tt.Click("多选")
	tt.Frame()
	_ = tt.Click("第1首")
	tt.Frame()
	_ = tt.Click("取消收藏")
	tt.Frame()
	if s.sel.dialog != selectionDialogUnfavorite {
		t.Fatal("取消收藏应先弹二次确认")
	}
	if err := tt.Click("确认取消收藏"); err != nil {
		t.Fatalf("点击确认取消失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.sel.busy && s.sel.err != ""
	})
	if !s.sel.active || !s.isSelected(0) || s.selectionCount() != 1 {
		t.Fatalf("失败后应保留选择态：active=%v count=%d", s.sel.active, s.selectionCount())
	}
	if !strings.Contains(s.sel.err, "服务端拒绝") {
		t.Fatalf("失败提示应含简要原因: %q", s.sel.err)
	}
	tt.Frame()
	if !tt.HasText("取消收藏失败") {
		t.Fatal("操作条上应显示失败原因")
	}
}

func TestSelectionAddToPlaylist(t *testing.T) {
	updates := make(chan func(), 64)
	var gotID uint64
	var gotIDs []string
	var calls int32
	s := selectionSearchShell(ShellDeps{
		Update: func(fn func()) { updates <- fn },
		MyPlaylists: func(context.Context) ([]PlaylistRow, error) {
			return []PlaylistRow{
				{CloudListID: 11, Title: "通勤", Kind: "owned"},
				{CloudListID: 12, Title: "收藏合集", Kind: "collected"},
			}, nil
		},
		AddPlaylistTracks: func(_ context.Context, cloudListID uint64, songs []domain.SearchSong) error {
			atomic.AddInt32(&calls, 1)
			gotID = cloudListID
			gotIDs = gotIDs[:0]
			for _, song := range songs {
				gotIDs = append(gotIDs, song.ID)
			}
			return nil
		},
	}, 3)
	s.playlists = []PlaylistRow{
		{CloudListID: 11, Title: "通勤", Kind: "owned"},
		{CloudListID: 12, Title: "收藏合集", Kind: "collected"},
	}
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	_ = tt.Click("多选")
	tt.Frame()
	_ = tt.Click("第1首")
	tt.Frame()
	_ = tt.Click("第3首")
	tt.Frame()
	if err := tt.Click("加入歌单"); err != nil {
		t.Fatalf("点击加入歌单失败: %v", err)
	}
	tt.Frame()
	if s.sel.dialog != selectionDialogAddToPlaylist {
		t.Fatal("应打开歌单选择弹窗")
	}
	if err := tt.Click("通勤"); err != nil {
		t.Fatalf("选择目标歌单失败: %v", err)
	}
	tt.Frame()
	if s.sel.targetPlaylist != 11 {
		t.Fatalf("目标歌单应为 11，实际 %d", s.sel.targetPlaylist)
	}
	if err := tt.Click("加入「通勤」"); err != nil {
		t.Fatalf("确认加入失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.sel.busy && !s.sel.active
	})
	if gotID != 11 {
		t.Fatalf("加入歌单 ID 不符: %d", gotID)
	}
	want := []string{"101", "103"}
	if len(gotIDs) != 2 || gotIDs[0] != want[0] || gotIDs[1] != want[1] {
		t.Fatalf("加入歌单歌曲顺序不符: %v", gotIDs)
	}
	if !strings.Contains(s.notice, "加入「通勤」") {
		t.Fatalf("成功提示不符: %q", s.notice)
	}
}

func TestSelectionBatchRemoveTrackOrder(t *testing.T) {
	updates := make(chan func(), 64)
	var gotFiles []uint64
	var calls int32
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { updates <- fn },
		RemovePlaylistTracks: func(_ context.Context, _ uint64, files []uint64) error {
			atomic.AddInt32(&calls, 1)
			gotFiles = append([]uint64(nil), files...)
			return nil
		},
		PlaylistTracksDetailed: func(context.Context, uint64) ([]PlaylistTrackRow, uint64, error) {
			return nil, 10, nil
		},
		SortPlaylistTracks: func(context.Context, uint64, uint64, []uint64) error { return nil },
	})
	ownedDetail(s, 101, 102, 103)
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	_ = tt.Click("多选")
	tt.Frame()
	_ = tt.Click("3. 第3首  ·  歌手")
	tt.Frame()
	_ = tt.Click("1. 第1首  ·  歌手")
	tt.Frame()
	if err := tt.Click("移出所选"); err != nil {
		t.Fatalf("点击移出所选失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("确认移出"); err != nil {
		t.Fatalf("点击确认移出失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.sel.busy
	})
	want := []uint64{101, 103}
	if len(gotFiles) != 2 || gotFiles[0] != want[0] || gotFiles[1] != want[1] {
		t.Fatalf("批量移出 file_id 顺序不符: %v", gotFiles)
	}
	if !strings.Contains(s.notice, "已从歌单移出 2 首") {
		t.Fatalf("成功提示不符: %q", s.notice)
	}
}

func TestSelectionQueueOrder(t *testing.T) {
	s := selectionSearchShell(ShellDeps{}, 3)
	q := newLocalQueue()
	s.queue = q
	s.queue.OnChange(func() {})
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	_ = tt.Click("多选")
	tt.Frame()
	_ = tt.Click("第3首")
	tt.Frame()
	_ = tt.Click("第1首")
	tt.Frame()
	if err := tt.Click("加入队列"); err != nil {
		t.Fatalf("点击加入队列失败: %v", err)
	}
	tt.Frame()
	items := q.Items()
	if len(items) != 2 || items[0].ID != "101" || items[1].ID != "103" {
		t.Fatalf("队列追加顺序不符: %+v", items)
	}
}

func TestReorderTrackFiles(t *testing.T) {
	files := []uint64{101, 102, 103, 104}
	cases := []struct {
		name string
		rows []int
		to   int
		want []uint64
	}{
		{"单行下移一格", []int{0}, 2, []uint64{102, 101, 103, 104}},
		{"单行移到末尾", []int{0}, 4, []uint64{102, 103, 104, 101}},
		{"单行移到最前", []int{2}, 0, []uint64{103, 101, 102, 104}},
		{"无效下标忽略", []int{9}, 1, []uint64{101, 102, 103, 104}},
		{"重复下标只移一次", []int{1, 1}, 3, []uint64{101, 103, 102, 104}},
	}
	for _, c := range cases {
		got := reorderTrackFiles(files, c.rows, c.to)
		if !sameUint64s(got, c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPlaylistDragReorderSubmitsNewOrder(t *testing.T) {
	updates := make(chan func(), 64)
	var gotFiles []uint64
	var calls int32
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { updates <- fn },
		SortPlaylistTracks: func(_ context.Context, _ uint64, _ uint64, files []uint64) error {
			atomic.AddInt32(&calls, 1)
			gotFiles = append([]uint64(nil), files...)
			return nil
		},
		PlaylistTracksDetailed: func(context.Context, uint64) ([]PlaylistTrackRow, uint64, error) {
			return nil, 10, nil
		},
	})
	ownedDetail(s, 101, 102, 103)
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()

	from, ok := tt.Find("1. 第1首  ·  歌手")
	if !ok {
		t.Fatal("找不到第 1 行")
	}
	to, ok := tt.Find("3. 第3首  ·  歌手")
	if !ok {
		t.Fatal("找不到第 3 行")
	}
	x := from.X + 30
	y := from.Y + from.H/2
	tt.Press(x, y)
	for k := 1; k <= 6; k++ {
		f := float32(k) / 6
		tt.Move(x, y+(to.Y+to.H-4-y)*f)
	}
	tt.Release(x, to.Y+to.H-4)
	tt.Frame()
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.detailBusy
	})
	want := []uint64{102, 103, 101}
	if !sameUint64s(gotFiles, want) {
		t.Fatalf("拖拽提交顺序不符: %v, want %v", gotFiles, want)
	}
}

func TestAlbumSelectionToolbar(t *testing.T) {
	s := newTestShell(ShellDeps{
		SetFavoriteBatch: func(context.Context, []domain.SearchSong, bool) (int, error) { return 0, nil },
	})
	s.page = pageAlbum
	s.albumTitle = "测试专辑"
	s.albumSongs.state = stateLoaded
	s.albumSongs.rows = []SearchRow{
		rowOfSong(song("201", "专辑第一首")),
		rowOfSong(song("202", "专辑第二首")),
	}
	s.albumSongGen = 1
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("专辑页进入多选失败: %v", err)
	}
	tt.Frame()
	if s.sel.scope != selectionScopeAlbum {
		t.Fatalf("应在专辑列表多选，scope=%v", s.sel.scope)
	}
	if err := tt.Click("1. 专辑第一首  ·  歌手"); err != nil {
		t.Fatalf("点击专辑行失败: %v", err)
	}
	tt.Frame()
	if !s.isSelected(0) || !tt.HasText("已选 1 首") {
		t.Fatal("专辑多选点行应切换选中并更新计数")
	}
	if tt.HasText("移出所选") {
		t.Fatal("专辑列表不应出现歌单移出入口")
	}
}

func TestCollectedPlaylistSelectionIsReadOnly(t *testing.T) {
	s := newTestShell(ShellDeps{
		SetFavoriteBatch: func(context.Context, []domain.SearchSong, bool) (int, error) { return 0, nil },
		AddPlaylistTracks: func(context.Context, uint64, []domain.SearchSong) error {
			return nil
		},
		RemovePlaylistTracks: func(context.Context, uint64, []uint64) error { return nil },
		SortPlaylistTracks:   func(context.Context, uint64, uint64, []uint64) error { return nil },
	})
	s.page = pagePlaylist
	s.detailRow = PlaylistRow{CloudListID: 12, Title: "收藏歌单", Kind: "collected", SongCount: 2}
	s.detailTracks = []SearchRow{
		rowOfSong(song("301", "收藏一")),
		rowOfSong(song("302", "收藏二")),
	}
	s.detailState = stateLoaded
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if tt.HasText("移出") || tt.HasText("下移") {
		t.Fatal("收藏歌单不应有行级写操作按钮")
	}
	if err := tt.Click("多选"); err != nil {
		t.Fatalf("收藏歌单进入多选失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("1. 收藏一  ·  歌手"); err != nil {
		t.Fatalf("点击收藏歌单行失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("收藏所选") || !tt.HasText("加入歌单") || !tt.HasText("加入队列") {
		t.Fatal("收藏歌单多选应保留收藏/加入歌单/加入队列")
	}
	if tt.HasText("移出所选") {
		t.Fatal("收藏歌单多选不应出现「移出所选」")
	}
}
