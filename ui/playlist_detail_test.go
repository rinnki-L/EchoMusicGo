package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestPlaylistDetailHeader 钉住歌单详情头部对齐上游的要素：大封面版头、统计、动作。
func TestPlaylistDetailHeader(t *testing.T) {
	s := newTestShell(ShellDeps{
		RenamePlaylist: func(context.Context, uint64, string, uint64, int64) error { return nil },
		DeletePlaylist: func(context.Context, uint64) error { return nil },
	})
	ownedDetail(s, 9001, 9002) // pagePlaylist + loaded tracks + owned row(Revision/SortIndex)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	for _, want := range []string{"我的歌单", "自建歌单", "2 首歌曲", "播放全部", "随机播放", "重命名", "删除歌单"} {
		if !tt.HasText(want) {
			t.Errorf("歌单详情头部缺少 %q", want)
		}
	}
}

func TestImportDialogOpens(t *testing.T) {
	s := newTestShell(ShellDeps{
		ImportPlaylist: func(context.Context, string) (*ImportTaskRow, error) { return &ImportTaskRow{}, nil },
	})
	s.loggedIn = true
	s.page = pageLibrary
	s.libraryState = stateLoaded
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("导入"); err != nil {
		t.Fatalf("点击导入失败: %v", err)
	}
	tt.Frame()
	if !s.importDialogOpen || !tt.HasText("歌单分享链接") || !tt.HasText("取消") {
		t.Fatalf("导入对话框未打开: open=%v", s.importDialogOpen)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("取消导入失败: %v", err)
	}
	tt.Frame()
	if s.importDialogOpen {
		t.Fatal("取消后导入对话框应关闭")
	}
}

func TestSortDialogOpens(t *testing.T) {
	s := newTestShell(ShellDeps{
		SortLibrary: func(context.Context, []LibrarySortOrder) error { return nil },
	})
	s.loggedIn = true
	s.page = pageLibrary
	s.libraryState = stateLoaded
	s.playlists = []PlaylistRow{
		{CloudListID: 1, Title: "A", Kind: "owned"},
		{CloudListID: 2, Title: "B", Kind: "owned"},
	}
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("歌单排序"); err != nil {
		t.Fatalf("点击歌单排序失败: %v", err)
	}
	tt.Frame()
	if !s.librarySortMode || !tt.HasText("完成") {
		t.Fatalf("排序对话框未打开: sort=%v", s.librarySortMode)
	}
	if !tt.HasText("上移歌单") && !tt.HasText("下移歌单") {
		t.Fatal("排序对话框应显示上移/下移")
	}
}
