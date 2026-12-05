package ui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// pumpUpdates 是帧测试里驱动后台写操作的事件泵：把 Update 投递的闭包在测试
// goroutine 上逐个执行，直到 done 成立或超时。与真实窗口的 win.Update 同构，
// 避免后台 goroutine 直接改状态与帧构建抢状态（LESSON.md §五）。
func pumpUpdates(t *testing.T, updates <-chan func(), done func() bool) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for !done() {
		select {
		case fn := <-updates:
			fn()
		case <-deadline:
			t.Fatal("等待界面更新超时")
		}
	}
}

// ownedDetail 构造一个已加载的自建歌单详情（带 file_id 与 revision）。
func ownedDetail(s *Shell, files ...uint64) {
	s.page = pagePlaylist
	s.detailRow = PlaylistRow{CloudListID: 7, Title: "我的歌单", Kind: "owned", Revision: 5, SortIndex: 2}
	s.detailTracks = make([]SearchRow, len(files))
	for i, f := range files {
		s.detailTracks[i] = rowOfSong(song(itoa(int(f)), "第"+itoa(i+1)+"首"))
	}
	s.detailFiles = append([]uint64(nil), files...)
	s.detailRevision = 9
	s.detailState = stateLoaded
	s.detailBusy = false
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

// ---------------- 新建歌单 ----------------

func TestLibraryCreateButtonShowsInput(t *testing.T) {
	s := newTestShell(ShellDeps{
		CreatePlaylist: func(context.Context, string, bool) (uint64, error) { return 0, nil },
	})
	s.loggedIn = true
	s.page = pageLibrary
	s.libraryState = stateLoaded

	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("新建歌单") {
		t.Fatal("已登录且接入创建服务时应显示「新建歌单」按钮")
	}
	if err := tt.Click("新建歌单"); err != nil {
		t.Fatalf("点击新建歌单失败: %v", err)
	}
	tt.Frame()
	if !s.libraryCreating {
		t.Fatal("点击后应进入创建输入态")
	}
	if !tt.HasText("创建") || !tt.HasText("取消") {
		t.Fatal("创建输入行应显示「创建」「取消」")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	tt.Frame()
	if s.libraryCreating {
		t.Fatal("取消后应退出创建态")
	}
}

func TestLibraryCreateExecutes(t *testing.T) {
	updates := make(chan func(), 16)
	var calls int32
	var gotTitle string
	var gotPrivate bool
	s := newTestShell(ShellDeps{
		CreatePlaylist: func(_ context.Context, title string, private bool) (uint64, error) {
			atomic.AddInt32(&calls, 1)
			gotTitle, gotPrivate = title, private
			return 123, nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loggedIn = true
	s.page = pageLibrary
	s.libraryState = stateLoaded
	s.libraryCreating = true
	s.newPlaylistTitle = "  我的新歌单  "

	s.submitCreatePlaylist()
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.libraryBusy && strings.Contains(s.notice, "已创建歌单")
	})
	if gotTitle != "我的新歌单" {
		t.Fatalf("标题应去掉首尾空格，实际 %q", gotTitle)
	}
	if gotPrivate {
		t.Fatal("默认应创建公开歌单（private=false）")
	}
	if s.libraryCreating || s.newPlaylistTitle != "" {
		t.Fatalf("创建成功后应清空输入态：creating=%v title=%q", s.libraryCreating, s.newPlaylistTitle)
	}
}

func TestLibraryCreateEmptyTitleRejected(t *testing.T) {
	var calls int32
	s := newTestShell(ShellDeps{
		CreatePlaylist: func(context.Context, string, bool) (uint64, error) {
			atomic.AddInt32(&calls, 1)
			return 0, nil
		},
	})
	s.libraryCreating = true
	s.newPlaylistTitle = "   "
	s.submitCreatePlaylist()
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatal("空标题不应调用创建服务")
	}
	if !strings.Contains(s.notice, "不能为空") {
		t.Fatalf("空标题应提示，实际 %q", s.notice)
	}
}

// ---------------- 歌单详情按钮显隐 ----------------

func TestPlaylistManageButtonsOnlyForOwned(t *testing.T) {
	deps := ShellDeps{
		PlaylistTracksDetailed: func(context.Context, uint64) ([]PlaylistTrackRow, uint64, error) {
			return nil, 0, nil
		},
		RenamePlaylist:       func(context.Context, uint64, string, uint64, int64) error { return nil },
		DeletePlaylist:       func(context.Context, uint64) error { return nil },
		RemovePlaylistTracks: func(context.Context, uint64, []uint64) error { return nil },
		SortPlaylistTracks:   func(context.Context, uint64, uint64, []uint64) error { return nil },
	}

	owned := newTestShell(deps)
	ownedDetail(owned, 101, 102)
	tt := ui.NewTester(ShellView(owned), 900, 600)
	tt.Frame()
	if !tt.HasText("重命名") || !tt.HasText("删除歌单") {
		t.Fatal("自建歌单应显示「重命名」「删除歌单」")
	}
	if !tt.HasText("移出") {
		t.Fatal("自建歌单曲目行应显示「移出」")
	}
	if tt.HasText("上移") || tt.HasText("下移") {
		t.Fatal("上移/下移已由头部三种排序取代，不应再出现在行尾")
	}
	if !tt.HasText("排序 · 默认顺序") {
		t.Fatal("自建歌单应显示排序胶囊")
	}

	collected := newTestShell(deps)
	collected.page = pagePlaylist
	collected.detailRow = PlaylistRow{CloudListID: 8, Title: "收藏歌单", Kind: "collected"}
	collected.detailTracks = []SearchRow{rowOfSong(song("1", "一"))}
	collected.detailFiles = []uint64{201}
	collected.detailState = stateLoaded
	tt = ui.NewTester(ShellView(collected), 900, 600)
	tt.Frame()
	if tt.HasText("重命名") || tt.HasText("删除歌单") {
		t.Fatal("收藏歌单不应显示「重命名」「删除歌单」")
	}
	if tt.HasText("移出") {
		t.Fatal("收藏歌单不应显示「移出」")
	}
}

func TestPlaylistBusyShowsProcessing(t *testing.T) {
	s := newTestShell(ShellDeps{
		RemovePlaylistTracks: func(context.Context, uint64, []uint64) error { return nil },
		SortPlaylistTracks:   func(context.Context, uint64, uint64, []uint64) error { return nil },
	})
	ownedDetail(s, 101, 102)
	s.detailBusy = true
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("处理中") {
		t.Fatal("写操作进行中应显示「处理中…」并隐藏行内按钮")
	}
	if tt.HasText("移出") {
		t.Fatal("处理中不应再显示「移出」按钮")
	}
}

// ---------------- 重命名 ----------------

func TestPlaylistRenameConfirmCancel(t *testing.T) {
	s := newTestShell(ShellDeps{
		RenamePlaylist: func(context.Context, uint64, string, uint64, int64) error { return nil },
	})
	ownedDetail(s, 101)
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()

	if err := tt.Click("重命名"); err != nil {
		t.Fatalf("点击重命名失败: %v", err)
	}
	tt.Frame()
	if !s.detailRenaming || !tt.HasText("确定重命名") {
		t.Fatal("点「重命名」应展开输入与「确定重命名」")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	tt.Frame()
	if s.detailRenaming {
		t.Fatal("取消后应退出重命名态")
	}
}

func TestPlaylistRenameExecutes(t *testing.T) {
	updates := make(chan func(), 16)
	var calls int32
	var gotID, gotRev uint64
	var gotTitle string
	var gotSort int64
	s := newTestShell(ShellDeps{
		RenamePlaylist: func(_ context.Context, id uint64, title string, rev uint64, sortIndex int64) error {
			atomic.AddInt32(&calls, 1)
			gotID, gotTitle, gotRev, gotSort = id, title, rev, sortIndex
			return nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	ownedDetail(s, 101)
	s.detailRevision = 0 // 强制回落到 detailRow.Revision=5
	s.detailRenaming = true
	s.detailRenameInput = "  新名字  "

	s.submitRename()
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.detailBusy && strings.Contains(s.notice, "已重命名")
	})
	if gotID != 7 || gotTitle != "新名字" || gotRev != 5 || gotSort != 2 {
		t.Fatalf("改名入参不符：id=%d title=%q rev=%d sort=%d", gotID, gotTitle, gotRev, gotSort)
	}
	if s.detailRow.Title != "新名字" {
		t.Fatalf("改名后标题未更新: %q", s.detailRow.Title)
	}
}

func TestPlaylistRenameEmptyTitleRejected(t *testing.T) {
	var calls int32
	s := newTestShell(ShellDeps{
		RenamePlaylist: func(context.Context, uint64, string, uint64, int64) error {
			atomic.AddInt32(&calls, 1)
			return nil
		},
	})
	ownedDetail(s, 101)
	s.detailRenaming = true
	s.detailRenameInput = "   "
	s.submitRename()
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatal("空标题不应调用改名服务")
	}
	if !strings.Contains(s.notice, "不能为空") {
		t.Fatalf("空标题应提示，实际 %q", s.notice)
	}
}

func TestPlaylistRenameFailureNotice(t *testing.T) {
	updates := make(chan func(), 16)
	var calls int32
	s := newTestShell(ShellDeps{
		RenamePlaylist: func(context.Context, uint64, string, uint64, int64) error {
			atomic.AddInt32(&calls, 1)
			return errors.New("网络连接失败")
		},
		Update: func(fn func()) { updates <- fn },
	})
	ownedDetail(s, 101)
	s.detailRenaming = true
	s.detailRenameInput = "新名字"

	s.submitRename()
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.detailBusy && strings.Contains(s.notice, "失败")
	})
	if !strings.Contains(s.notice, "网络连接失败") {
		t.Fatalf("失败提示应含简要原因，实际 %q", s.notice)
	}
}

// ---------------- 删除 ----------------

func TestPlaylistDeleteNeedsConfirmation(t *testing.T) {
	var calls int32
	s := newTestShell(ShellDeps{
		DeletePlaylist: func(context.Context, uint64) error {
			atomic.AddInt32(&calls, 1)
			return nil
		},
	})
	ownedDetail(s, 101)
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()

	if err := tt.Click("删除歌单"); err != nil {
		t.Fatalf("点击删除歌单失败: %v", err)
	}
	tt.Frame()
	if !s.detailDeleteConfirm {
		t.Fatal("点一次「删除歌单」应进入二次确认，不能直接删除")
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatal("二次确认前不应真正调用删除")
	}
	if !tt.HasText("确认删除") || !tt.HasText("取消") {
		t.Fatal("二次确认应显示「确认删除」「取消」")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	tt.Frame()
	if s.detailDeleteConfirm {
		t.Fatal("取消后应退出二次确认")
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatal("取消后不应删除")
	}
}

func TestPlaylistDeleteExecutes(t *testing.T) {
	updates := make(chan func(), 16)
	var calls int32
	var gotID uint64
	s := newTestShell(ShellDeps{
		DeletePlaylist: func(_ context.Context, id uint64) error {
			atomic.AddInt32(&calls, 1)
			gotID = id
			return nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	ownedDetail(s, 101)
	s.detailDeleteConfirm = true

	s.confirmDeletePlaylist()
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.detailBusy && s.page == pageLibrary && strings.Contains(s.notice, "已删除歌单")
	})
	if gotID != 7 {
		t.Fatalf("删除的 cloud_list_id 不符: %d", gotID)
	}
}

// ---------------- 移出 / 排序 ----------------

func TestPlaylistRemoveTrackExecutes(t *testing.T) {
	updates := make(chan func(), 16)
	var calls int32
	var gotFiles []uint64
	s := newTestShell(ShellDeps{
		RemovePlaylistTracks: func(_ context.Context, id uint64, files []uint64) error {
			atomic.AddInt32(&calls, 1)
			gotFiles = append([]uint64(nil), files...)
			return nil
		},
		PlaylistTracksDetailed: func(context.Context, uint64) ([]PlaylistTrackRow, uint64, error) {
			return []PlaylistTrackRow{
				{Row: rowOfSong(song("101", "第1首")), FileID: 101},
				{Row: rowOfSong(song("103", "第3首")), FileID: 103},
			}, 10, nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	ownedDetail(s, 101, 102, 103)

	s.removeTrack(1)
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.detailBusy && s.detailState == stateLoaded && strings.Contains(s.notice, "移出")
	})
	if len(gotFiles) != 1 || gotFiles[0] != 102 {
		t.Fatalf("移出的 file_id 不符: %v", gotFiles)
	}
	if len(s.detailTracks) != 2 {
		t.Fatalf("移出后应重读到 2 首，实际 %d", len(s.detailTracks))
	}
}

// 拖动排序提交整份 file_id 顺序（上移/下移按钮已由页头「排序」胶囊取代）。
func TestPlaylistSortSubmitsWholeList(t *testing.T) {
	updates := make(chan func(), 16)
	var calls int32
	var gotFiles []uint64
	var gotRev uint64
	s := newTestShell(ShellDeps{
		SortPlaylistTracks: func(_ context.Context, id uint64, revision uint64, files []uint64) error {
			atomic.AddInt32(&calls, 1)
			gotRev = revision
			gotFiles = append([]uint64(nil), files...)
			return nil
		},
		PlaylistTracksDetailed: func(context.Context, uint64) ([]PlaylistTrackRow, uint64, error) {
			return []PlaylistTrackRow{
				{Row: rowOfSong(song("102", "第2首")), FileID: 102},
				{Row: rowOfSong(song("101", "第1首")), FileID: 101},
				{Row: rowOfSong(song("103", "第3首")), FileID: 103},
			}, 10, nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	ownedDetail(s, 101, 102, 103)

	s.sortTracks([]uint64{102, 101, 103}) // 把第 2 首挪到最前
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.detailBusy && s.detailState == stateLoaded && strings.Contains(s.notice, "调整曲序")
	})
	want := []uint64{102, 101, 103}
	if len(gotFiles) != len(want) {
		t.Fatalf("排序 file 列表长度不符: %v", gotFiles)
	}
	for i := range want {
		if gotFiles[i] != want[i] {
			t.Fatalf("排序顺序不符: %v, want %v", gotFiles, want)
		}
	}
	if gotRev != 9 {
		t.Fatalf("排序应带 detailRevision=9，实际 %d", gotRev)
	}
}

func TestPlaylistRemoveTrackFailureNotice(t *testing.T) {
	updates := make(chan func(), 16)
	var calls int32
	s := newTestShell(ShellDeps{
		RemovePlaylistTracks: func(context.Context, uint64, []uint64) error {
			atomic.AddInt32(&calls, 1)
			return errors.New("服务端拒绝")
		},
		Update: func(fn func()) { updates <- fn },
	})
	ownedDetail(s, 101)

	s.removeTrack(0)
	pumpUpdates(t, updates, func() bool {
		return atomic.LoadInt32(&calls) == 1 && !s.detailBusy && strings.Contains(s.notice, "失败")
	})
	if !strings.Contains(s.notice, "服务端拒绝") {
		t.Fatalf("失败提示应含简要原因，实际 %q", s.notice)
	}
}

// 连接层契约：main.go 用 *domain.SongSummary 映射详情行。
func TestNewPlaylistTrackRow(t *testing.T) {
	row := NewPlaylistTrackRow(domain.SongSummary{ID: "9", Title: "歌", Hash: "h"}, 88)
	if row.Row.Title != "歌" || row.FileID != 88 || row.Row.Song.ID != "9" {
		t.Fatalf("详情行映射不符: %+v", row)
	}
}

// 歌单封面：点「更换封面」→ 选文件 → 上传 → 更新 detailRow.CoverURL 并提示。
func TestPlaylistCoverUpload(t *testing.T) {
	updates := make(chan func(), 64)
	var gotPath string
	var gotID, gotRev uint64
	s := newTestShell(ShellDeps{
		Update:        func(fn func()) { updates <- fn },
		PickImageFile: func() (string, error) { return "/tmp/cover.png", nil },
		UploadPlaylistCover: func(ctx context.Context, cloudListID, revision uint64, sortIndex int64, path string) (string, error) {
			gotID, gotRev, gotPath = cloudListID, revision, path
			return "http://img/new.png", nil
		},
	})
	ownedDetail(s)

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if err := tt.Click("更换封面"); err != nil {
		t.Fatalf("点击更换封面失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool {
		return !s.detailBusy && s.detailRow.CoverURL == "http://img/new.png"
	})
	if gotID != 7 || gotRev != 9 || gotPath != "/tmp/cover.png" {
		t.Fatalf("上传参数不符: id=%d rev=%d path=%q", gotID, gotRev, gotPath)
	}
	if !strings.Contains(s.notice, "封面已更新") {
		t.Fatalf("notice=%q", s.notice)
	}
}

// 用户取消文件选择：不报错、不提示成功，恢复按钮。
func TestPlaylistCoverUploadCanceled(t *testing.T) {
	updates := make(chan func(), 64)
	called := false
	s := newTestShell(ShellDeps{
		Update:        func(fn func()) { updates <- fn },
		PickImageFile: func() (string, error) { return "", nil },
		UploadPlaylistCover: func(ctx context.Context, cloudListID, revision uint64, sortIndex int64, path string) (string, error) {
			called = true
			return "", nil
		},
	})
	ownedDetail(s)
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if err := tt.Click("更换封面"); err != nil {
		t.Fatalf("点击更换封面失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool { return !s.detailBusy })
	if called {
		t.Fatal("取消选择不应调用上传")
	}
	if strings.Contains(s.notice, "封面") {
		t.Fatalf("取消不应提示封面结果：%q", s.notice)
	}
}
