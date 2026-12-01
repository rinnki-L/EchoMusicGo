package ui

// 阶段二：自绘标题栏的行为测试。
//
// 只测视图能决定的部分（导航、搜索提交、窗口按钮回调、最大化图标），
// 真实窗口的拖动/缩放/系统按钮隐藏属于窗口后端，由手工验收覆盖。

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/api/rankcatalog"
)

// 标题栏搜索框在任意页面提交后都应切到搜索页并开始搜索。
func TestTitleBarSearchSubmitsFromAnyPage(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageDiscover
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	if err := tt.Click("全局搜索"); err != nil {
		t.Fatalf("点击标题栏搜索框失败: %v", err)
	}
	tt.Type("晴天")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if s.page != pageSearch {
		t.Fatalf("提交后应切到搜索页，实际 page=%v", s.page)
	}
	if s.query != "晴天" || s.searchKeyword != "晴天" {
		t.Fatalf("查询未落到共享状态：query=%q keyword=%q", s.query, s.searchKeyword)
	}
	if !s.searchCommitted {
		t.Fatal("提交后应进入已提交态（收起联想）")
	}
}

// 标题栏后退/前进共用 Shell 的返回栈；新的分支导航会清空前进栈。
func TestTitleBarBackForwardStacks(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageDiscover
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	s.openAlbum(7, "测试专辑")
	tt.Frame()

	if err := tt.Click("后退"); err != nil {
		t.Fatalf("点击后退失败: %v", err)
	}
	tt.Frame()
	if s.page != pageDiscover {
		t.Fatalf("后退后应回发现页，实际 page=%v", s.page)
	}
	if len(s.forward) != 1 || s.forward[0].p != pageAlbum || s.forward[0].id != 7 {
		t.Fatalf("前进栈 = %+v", s.forward)
	}

	if err := tt.Click("前进"); err != nil {
		t.Fatalf("点击前进失败: %v", err)
	}
	tt.Frame()
	if s.page != pageAlbum || s.albumID != 7 {
		t.Fatalf("前进后应回专辑详情：page=%v id=%d", s.page, s.albumID)
	}
	if len(s.forward) != 0 || len(s.back) != 1 {
		t.Fatalf("前进后栈状态不符：forward=%+v back=%+v", s.forward, s.back)
	}

	// 侧栏导航是新分支：前进历史作废。
	s.navigate(pageSearch)
	if len(s.forward) != 0 {
		t.Fatalf("新的导航应清空前进栈：%+v", s.forward)
	}
}

// 标题栏搜索框与搜索页输入框共享 s.query：任一框输入都对另一方可见，
// 焦点也不因每帧重建而丢失（c.Key("searchInput") 固定身份）。
func TestTitleBarSearchFocusAndSharedQuery(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	if err := tt.Click("全局搜索"); err != nil {
		t.Fatalf("点击标题栏搜索框失败: %v", err)
	}
	tt.Type("a")
	tt.Frame()
	tt.Frame()
	// 不重新点击：焦点应仍在标题栏输入框，继续输入应追加。
	tt.Type("b")
	tt.Frame()
	if s.query != "ab" {
		t.Fatalf("标题栏输入焦点丢失：query=%q", s.query)
	}

	// 切到搜索页自己的输入框继续输入：它必须已同步到 "ab"。
	if err := tt.Click("搜索关键词"); err != nil {
		t.Fatalf("点击搜索页输入框失败: %v", err)
	}
	tt.Frame()
	tt.Type("c")
	tt.Frame()
	if s.query != "abc" {
		t.Fatalf("两个输入框共享 query 失败：query=%q", s.query)
	}
}

// 空前进栈时按钮仍在（禁用外观），点击不 panic、不改变页面。
func TestTitleBarForwardDisabledAtStart(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageDiscover
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	if err := tt.Click("前进"); err != nil {
		t.Fatalf("点击前进失败: %v", err)
	}
	tt.Frame()
	if s.page != pageDiscover {
		t.Fatalf("空前进栈不应切页，实际 page=%v", s.page)
	}
}

// 三个窗口按钮各自调用注入的窗口动作（ui 包不 import mygo 窗口层）。
func TestTitleBarWindowButtonsCallDeps(t *testing.T) {
	var minimized, maximized, closed int
	s := newTestShell(ShellDeps{
		MinimizeWindow:       func() { minimized++ },
		ToggleMaximizeWindow: func() { maximized++ },
		CloseWindow:          func() { closed++ },
	})
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	for _, tc := range []struct {
		label string
		got   *int
	}{
		{"最小化", &minimized},
		{"最大化", &maximized},
		{"关闭窗口", &closed},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("点击 %q 失败: %v", tc.label, err)
		}
		tt.Frame()
		if *tc.got != 1 {
			t.Fatalf("%q 回调次数 = %d, want 1", tc.label, *tc.got)
		}
	}
}

// 窗口最大化后按钮图标文案切到「还原」，退出最大化再切回「最大化」。
func TestTitleBarMaximizeIconFollowsWindowState(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	s.SetWindowMaximized(true)
	tt.Frame()
	if _, ok := tt.Find("还原"); !ok {
		t.Fatalf("最大化后应有「还原」按钮；文本=%v", tt.Texts())
	}
	if _, ok := tt.Find("最大化"); ok {
		t.Fatal("最大化后不应同时有「最大化」")
	}

	s.SetWindowMaximized(false)
	tt.Frame()
	if _, ok := tt.Find("最大化"); !ok {
		t.Fatal("还原后应回到「最大化」")
	}
}

// 刷新当前页：发现页重拉、云盘走 reloadCloud、曲目详情只给提示。
func TestTitleBarRefreshDispatch(t *testing.T) {
	// 后台回调必须经 channel 回测试线程，否则和帧构建抢状态（LESSON §五）。
	q := newCallbackQueue()
	var ranksCalls int
	s := newTestShell(ShellDeps{
		Update: q.update,
		Ranks: func(ctx context.Context) ([]rankcatalog.Rank, error) {
			ranksCalls++
			return nil, nil
		},
	})
	// 让发现页不因首帧懒加载而重复计数。
	s.discoveryStarted = true
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	before := ranksCalls

	if err := tt.Click("刷新当前页"); err != nil {
		t.Fatalf("点击刷新失败: %v", err)
	}
	q.wait(t, 1)
	tt.Frame()
	if ranksCalls <= before {
		t.Fatal("发现页刷新应重新拉取榜单")
	}

	// 曲目详情没有保存来源 ID：只给提示，不假装刷新。
	s.page = pageTracks
	s.tracksKind = "榜单"
	tt.Frame()
	if err := tt.Click("刷新当前页"); err != nil {
		t.Fatalf("点击刷新失败: %v", err)
	}
	tt.Frame()
	if s.notice == "" {
		t.Fatal("曲目详情页刷新应给出提示")
	}
}
