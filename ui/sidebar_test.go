package ui

import (
	"context"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 侧栏「我的歌单」子列表：登录后列出歌单，点击进歌单详情。
func TestSidebarShowsPlaylistsAndOpens(t *testing.T) {
	s := newTestShell(ShellDeps{
		MyPlaylists: func(ctx context.Context) ([]PlaylistRow, error) {
			return []PlaylistRow{{CloudListID: 7, Title: "我的最爱", Kind: "owned"}}, nil
		},
	})
	// 预置登录态与已加载歌单，绕过网络（preload 看到非 idle 不再触发）。
	s.loggedIn = true
	s.nickname = "测试用户"
	s.playlists = []PlaylistRow{{CloudListID: 7, Title: "我的最爱", Kind: "owned"}}
	s.libraryState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()
	if !tt.HasText("我的歌单") {
		t.Fatalf("侧栏缺少「我的歌单」标题；已渲染：%v", tt.Texts())
	}
	if !tt.HasText("我的最爱") {
		t.Fatalf("侧栏缺少歌单行；已渲染：%v", tt.Texts())
	}
	if err := tt.Click("我的最爱"); err != nil {
		t.Fatalf("点击侧栏歌单失败: %v", err)
	}
	tt.Frame()
	if s.page != pagePlaylist || s.detailRow.CloudListID != 7 {
		t.Fatalf("点击后 page=%v detailCloudID=%d", s.page, s.detailRow.CloudListID)
	}
}

// 导航区可滚动：歌单很多、窗口很矮时，底部账号/登录区不应被挤出可视区。
func TestSidebarScrollKeepsAccountVisible(t *testing.T) {
	s := newTestShell(ShellDeps{
		MyPlaylists: func(ctx context.Context) ([]PlaylistRow, error) { return nil, nil },
	})
	s.loggedIn = true
	s.nickname = "测试用户"
	s.libraryState = stateLoaded
	for i := 0; i < 40; i++ {
		s.playlists = append(s.playlists, PlaylistRow{
			CloudListID: uint64(i + 1), Title: fmt.Sprintf("歌单%02d", i), Kind: "owned",
		})
	}

	// 矮窗口：导航 + 40 个歌单远超可视线，账号区必须仍固定可见。
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("测试用户") || !tt.HasText("账号菜单") {
		t.Fatalf("登录/账号区被挤出可视区；已渲染：%v", tt.Texts())
	}
}

// 未登录时侧栏登录区（扫码登录）在最底部，歌单子列表不显示。
func TestSidebarAnonymousShowsLoginNotPlaylists(t *testing.T) {
	s := newTestShell(ShellDeps{
		MyPlaylists: func(ctx context.Context) ([]PlaylistRow, error) {
			return []PlaylistRow{{CloudListID: 7, Title: "我的最爱", Kind: "owned"}}, nil
		},
	})
	// 未登录：即使有 MyPlaylists 依赖也不显示歌单子列表。
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("扫码登录") {
		t.Fatalf("未登录应显示「扫码登录」；已渲染：%v", tt.Texts())
	}
	if tt.HasText("我的歌单") {
		t.Fatal("未登录不应显示「我的歌单」子列表")
	}
}

// 「我的歌单」标题行的刷新/导入/新建按钮（对照上游 SidebarPlaylistHeader 工具栏）。
func TestSidebarPlaylistHeaderActions(t *testing.T) {
	q := newCallbackQueue()
	s := newTestShell(ShellDeps{
		Update: q.update,
		CreatePlaylist: func(ctx context.Context, title string, private bool) (uint64, error) {
			return 1, nil
		},
		MyPlaylists: func(ctx context.Context) ([]PlaylistRow, error) {
			return []PlaylistRow{{CloudListID: 7, Title: "我的最爱", Kind: "owned"}}, nil
		},
	})
	s.loggedIn = true
	s.nickname = "测试用户"
	s.playlists = []PlaylistRow{{CloudListID: 7, Title: "我的最爱", Kind: "owned"}}
	s.libraryState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 900)
	tt.Frame()

	// 新建空歌单 → 全局「新建歌单」模态。
	if err := tt.Click("新建空歌单"); err != nil {
		t.Fatalf("点击新建空歌单失败: %v", err)
	}
	tt.Frame()
	if !s.libraryCreating || !tt.HasText("新建歌单") {
		t.Fatalf("应打开新建歌单模态：creating=%v", s.libraryCreating)
	}
	s.cancelCreatePlaylist()
	tt.Frame()

	// 导入外部歌单 → 全局「导入歌单」模态。
	if err := tt.Click("导入外部歌单"); err != nil {
		t.Fatalf("点击导入外部歌单失败: %v", err)
	}
	tt.Frame()
	if !s.importDialogOpen || !tt.HasText("导入歌单") {
		t.Fatalf("应打开导入歌单模态：importOpen=%v", s.importDialogOpen)
	}
	s.closePlaylistDialogs()
	tt.Frame()

	// 刷新歌单 → 触发一次 loadLibrary。
	before := s.libraryGen
	if err := tt.Click("刷新歌单"); err != nil {
		t.Fatalf("点击刷新歌单失败: %v", err)
	}
	if s.libraryGen == before {
		t.Fatal("点击「刷新歌单」应发起一次加载")
	}
	q.drain()
}
