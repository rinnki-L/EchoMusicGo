package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
)

// ---------------- 歌单分类标签（playlist_tags）帧测试 ----------------

func TestPlaylistTagsUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pagePlaylistTags
	s.loadPlaylistTags()
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if s.tagState != stateUnavailable {
		t.Fatalf("缺依赖应 unavailable: %v", s.tagState)
	}
	if !tt.HasText("未接入歌单标签服务") {
		t.Fatal("未接入文案未渲染")
	}
}

func TestPlaylistTagsErrorAndEmptyStates(t *testing.T) {
	updates := make(chan func(), 8)
	errShell := newTestShell(ShellDeps{
		PlaylistTags: func(context.Context) ([]PlaylistTagGroup, error) {
			return nil, errors.New("boom")
		},
		Update: func(fn func()) { updates <- fn },
	})
	errShell.page = pagePlaylistTags
	errShell.loadPlaylistTags()
	pumpUpdates(t, updates, func() bool { return errShell.tagState == stateError })
	if errShell.tagErr == "" {
		t.Fatal("错误原因应非空")
	}

	updates2 := make(chan func(), 8)
	emptyShell := newTestShell(ShellDeps{
		PlaylistTags: func(context.Context) ([]PlaylistTagGroup, error) {
			return nil, nil
		},
		Update: func(fn func()) { updates2 <- fn },
	})
	emptyShell.loadPlaylistTags()
	pumpUpdates(t, updates2, func() bool { return emptyShell.tagState == stateEmpty })
}

func TestPlaylistTagsLoadedAndSelectLoadsCards(t *testing.T) {
	updates := make(chan func(), 16)
	s := newTestShell(ShellDeps{
		PlaylistTags: func(context.Context) ([]PlaylistTagGroup, error) {
			return []PlaylistTagGroup{{ID: "1", Name: "语种", Children: []PlaylistTag{{ID: "11", Name: "华语"}}}}, nil
		},
		PlaylistsByCategory: func(_ context.Context, categoryID string) ([]playlistcard.PlaylistCard, error) {
			if categoryID != "11" {
				t.Fatalf("分类 id 不符: %q", categoryID)
			}
			return []playlistcard.PlaylistCard{{ID: "g1", Title: "华语热歌"}}, nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.page = pagePlaylistTags
	s.loadPlaylistTags()
	pumpUpdates(t, updates, func() bool { return s.tagState == stateLoaded })

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("语种") || !tt.HasText("华语") {
		t.Fatal("标签分组/子标签未渲染")
	}
	if err := tt.Click("华语"); err != nil {
		t.Fatalf("点击子标签失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool { return s.tagCardState == stateLoaded })
	tt.Frame()
	if len(s.tagCards) != 1 || s.tagCards[0].Title != "华语热歌" {
		t.Fatalf("按分类歌单未加载: %+v", s.tagCards)
	}
	if !tt.HasText("华语热歌") {
		t.Fatal("分类歌单卡未渲染")
	}
}

// ---------------- 导入歌单（import_playlist）帧测试 ----------------

func TestImportPlaylistValidation(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageImportPlaylist
	s.importURL = "  "
	s.submitImport()
	if s.importState != stateError || !strings.Contains(s.importErr, "链接") {
		t.Fatalf("空链接应报错: state=%v err=%q", s.importState, s.importErr)
	}
	s.importURL = "http://x"
	s.submitImport()
	if s.importState != stateError {
		t.Fatalf("非 https 链接应报错: %v", s.importState)
	}
}

func TestImportPlaylistUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.importURL = "https://music.kugou.com/playlist/1"
	s.submitImport()
	if s.importState != stateUnavailable {
		t.Fatalf("缺依赖应 unavailable: %v", s.importState)
	}
}

func TestImportPlaylistSuccess(t *testing.T) {
	updates := make(chan func(), 8)
	s := newTestShell(ShellDeps{
		ImportPlaylist: func(_ context.Context, url string) (*ImportTaskRow, error) {
			if url != "https://music.kugou.com/playlist/1" {
				t.Fatalf("url=%q", url)
			}
			total := uint64(10)
			status := int32(1)
			return &ImportTaskRow{TaskID: 42, Title: "我的导入", Total: &total, Status: &status}, nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loggedIn = true
	s.page = pageImportPlaylist
	s.importURL = "https://music.kugou.com/playlist/1"
	s.submitImport()
	pumpUpdates(t, updates, func() bool { return !s.importBusy && s.importState == stateLoaded })
	if s.importTask == nil || s.importTask.TaskID != 42 {
		t.Fatalf("导入任务未记录: %+v", s.importTask)
	}
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("我的导入") || !tt.HasText("已创建导入任务") {
		t.Fatal("导入结果卡片/提示未渲染")
	}
	// 刷新状态走 ImportPlaylistStatus。
	if !tt.HasText("刷新状态") {
		// taskID!=0 且 deps.ImportPlaylistStatus 为 nil 时不显示按钮，属预期。
	}
}

func TestImportStatusRefresh(t *testing.T) {
	updates := make(chan func(), 8)
	imported := uint64(7)
	s := newTestShell(ShellDeps{
		ImportPlaylistStatus: func(_ context.Context, ids []uint64) ([]ImportTaskRow, error) {
			if len(ids) != 1 || ids[0] != 42 {
				t.Fatalf("taskIDs=%v", ids)
			}
			return []ImportTaskRow{{TaskID: 42, Imported: &imported}}, nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.importTask = &ImportTaskRow{TaskID: 42}
	s.loadImportStatus(42)
	pumpUpdates(t, updates, func() bool { return len(s.importStatusRows) == 1 })
	if s.importStatusRows[0].Imported == nil || *s.importStatusRows[0].Imported != 7 {
		t.Fatalf("状态未更新: %+v", s.importStatusRows)
	}
}

// ---------------- 歌单库排序（playlist_sort）帧测试 ----------------

func TestLibrarySortMovesOwnedOnly(t *testing.T) {
	updates := make(chan func(), 8)
	var captured []LibrarySortOrder
	s := newTestShell(ShellDeps{
		SortLibrary: func(_ context.Context, targets []LibrarySortOrder) error {
			captured = targets
			return nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loggedIn = true
	// 展示顺序：自建 A、B，随后收藏 C（收藏不参与排序）。
	s.playlists = []PlaylistRow{
		{CloudListID: 1, Title: "A", Kind: "owned"},
		{CloudListID: 2, Title: "B", Kind: "owned"},
		{CloudListID: 9, Title: "C", Kind: "collected"},
	}
	s.page = pageLibrary
	s.libraryState = stateLoaded
	s.librarySortMode = true

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("上移歌单") && !tt.HasText("下移歌单") {
		t.Fatal("排序模式下应显示上移/下移按钮")
	}
	if err := tt.Click("下移歌单"); err != nil {
		t.Fatalf("点击下移失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool { return !s.librarySortBusy && captured != nil })
	// A 下移后顺序 B、A；targets 只含自建，position 依次 0、1。
	if len(captured) != 2 ||
		captured[0].CloudListID != 2 || captured[0].Position != 0 ||
		captured[1].CloudListID != 1 || captured[1].Position != 1 {
		t.Fatalf("排序目标不符: %+v", captured)
	}
	for _, target := range captured {
		if target.Kind != "owned" {
			t.Fatalf("收藏歌单不应参与排序: %+v", target)
		}
	}
}

func TestLibrarySortToggleRequiresDep(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.librarySortMode = false
	s.toggleLibrarySort()
	if s.librarySortMode {
		t.Fatal("缺依赖不应进入排序模式")
	}
	if s.notice == "" {
		t.Fatal("缺依赖应给出提示")
	}
	withDep := newTestShell(ShellDeps{SortLibrary: func(context.Context, []LibrarySortOrder) error { return nil }})
	withDep.toggleLibrarySort()
	if !withDep.librarySortMode {
		t.Fatal("有依赖应进入排序模式")
	}
}
