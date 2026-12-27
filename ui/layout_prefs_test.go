package ui

import (
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// normalizeOrder 过滤未知 id、去重，并把缺省里缺失的补到末尾，结果始终是
// 已知 id 的一个完整排列。
func TestNormalizeOrder(t *testing.T) {
	got := normalizeOrder([]string{"queue", "bogus", "mode", "queue"}, playerBarDefaultOrder)
	if len(got) != len(playerBarDefaultOrder) {
		t.Fatalf("应得到完整排列，实际 %v", got)
	}
	if !reflect.DeepEqual(got[:3], []string{"queue", "mode", "cast"}) {
		t.Fatalf("前缀应为 queue,mode,cast，实际 %v", got[:3])
	}
	// 空输入 => 缺省顺序。
	if !reflect.DeepEqual(normalizeOrder(nil, sidebarGroupDefaultOrder), sidebarGroupDefaultOrder) {
		t.Fatal("空输入应回退缺省顺序")
	}
}

// normalizeHidden 只保留已知 id、去重。
func TestNormalizeHidden(t *testing.T) {
	set := normalizeHidden([]string{"info", "bogus", "info", "queue"}, playerBarDefaultOrder)
	if !set["info"] || !set["queue"] || len(set) != 2 {
		t.Fatalf("隐藏集合不对：%v", set)
	}
}

// moveInOrder 越界即停、正常交换。
func TestMoveInOrder(t *testing.T) {
	if got := moveInOrder([]string{"a", "b", "c"}, "b", -1); !reflect.DeepEqual(got, []string{"b", "a", "c"}) {
		t.Fatalf("上移结果 %v", got)
	}
	if got := moveInOrder([]string{"a", "b", "c"}, "b", 1); !reflect.DeepEqual(got, []string{"a", "c", "b"}) {
		t.Fatalf("下移结果 %v", got)
	}
	if got := moveInOrder([]string{"a", "b", "c"}, "a", -1); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("越界上移不应改变：%v", got)
	}
	if got := moveInOrder([]string{"a", "b", "c"}, "x", 1); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("未知 id 不应改变：%v", got)
	}
}

// 读取持久化布局后，顺序/隐藏/折叠都落到界面状态。
func TestLoadLayoutPrefs(t *testing.T) {
	s := newTestShell(ShellDeps{
		LoadLayout: func() (UILayoutPrefs, error) {
			return UILayoutPrefs{
				PlayerBarOrder:      []string{"queue", "mode"},
				PlayerBarHidden:     []string{"info"},
				SidebarGroupOrder:   []string{"saved", "nav", "mine"},
				SidebarNavCollapsed: true,
			}, nil
		},
	})
	if !reflect.DeepEqual(s.playerBarOrder[:2], []string{"queue", "mode"}) {
		t.Fatalf("播放栏顺序未按序应用：%v", s.playerBarOrder)
	}
	if !s.playerBarHidden["info"] {
		t.Fatal("隐藏集合未应用")
	}
	if !reflect.DeepEqual(s.sidebarGroupOrder, []string{"saved", "nav", "mine"}) {
		t.Fatalf("侧栏分组顺序未应用：%v", s.sidebarGroupOrder)
	}
	if !s.sidebarNavCollapsed {
		t.Fatal("主导航折叠未应用")
	}
}

// 移动顺序 / 切换隐藏都会经 SaveLayout 落盘，且顺序确实变化。
func TestMovePlayerBarActionPersists(t *testing.T) {
	saved := make(chan UILayoutPrefs, 4)
	s := newTestShell(ShellDeps{SaveLayout: func(p UILayoutPrefs) error { saved <- p; return nil }})

	// 缺省第一项是 mode，往前移无效；往后移会与 queue 交换。
	s.movePlayerBarAction("mode", 1)
	if s.playerBarOrder[0] != "queue" || s.playerBarOrder[1] != "mode" {
		t.Fatalf("下移结果不对：%v", s.playerBarOrder[:2])
	}
	select {
	case p := <-saved:
		if p.PlayerBarOrder[0] != "queue" {
			t.Fatalf("落盘顺序不对：%v", p.PlayerBarOrder)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未调用 SaveLayout")
	}

	s.togglePlayerBarHidden("info")
	select {
	case p := <-saved:
		found := false
		for _, id := range p.PlayerBarHidden {
			if id == "info" {
				found = true
			}
		}
		if !found {
			t.Fatalf("隐藏 info 未落盘：%v", p.PlayerBarHidden)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未调用 SaveLayout（隐藏）")
	}
}

// 侧栏主导航折叠后顶级导航项不再渲染；展开后回来。
func TestSidebarNavCollapseHidesTopItems(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings // 避免首页正文也出现同名文字
	s.sidebarCollapsed = false

	s.sidebarNavCollapsed = false
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("听歌识曲") {
		t.Fatalf("主导航展开时应看到导航项：%v", tt.Texts())
	}

	s.sidebarNavCollapsed = true
	tt.Frame()
	if tt.HasText("听歌识曲") {
		t.Fatalf("主导航折叠后不应看到顶级导航项：%v", tt.Texts())
	}
}
