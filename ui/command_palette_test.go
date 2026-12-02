package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCommandPaletteFiltersAndRuns(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.cmdOpen = true
	s.cmdQuery = "云盘"
	items := s.filteredCommands()
	if len(items) != 1 || items[0].label != "云盘" {
		t.Fatalf("过滤结果 = %+v", items)
	}
	s.cmdSelected = 0
	s.runCommand(items)
	if s.cmdOpen {
		t.Fatal("执行后应关闭面板")
	}
	if s.page != pageCloud {
		t.Fatalf("执行后页面 = %v, want pageCloud", s.page)
	}
}

func TestCommandPaletteOpenCloseAndShortcut(t *testing.T) {
	s := newTestShell(ShellDeps{})
	if got := shortcutActionFor(ui.Ctrl, ui.KeyK); got != shortcutCommandPalette {
		t.Fatalf("Ctrl+K 映射 = %v, want command palette", got)
	}
	s.openCommandPalette()
	if !s.cmdOpen || s.cmdQuery != "" || s.cmdSelected != 0 {
		t.Fatalf("打开状态不对：%+v", s)
	}
	// 搜索不存在时应有空态而不是 panic。
	s.cmdQuery = "zzz不存在的命令"
	tt := ui.NewTester(ShellView(s), 800, 600)
	tt.Frame()
	if !tt.HasText("没有匹配的命令") {
		t.Fatalf("命令面板空态缺失：%q", tt.Texts())
	}
	s.closeCommandPalette()
	if s.cmdOpen {
		t.Fatal("关闭后 cmdOpen 仍为 true")
	}
}

func TestSidebarWidthClamp(t *testing.T) {
	cases := []struct{ in, want float32 }{
		{0, 0}, {-10, 0}, {100, 200}, {232, 232}, {500, 380},
	}
	for _, c := range cases {
		if got := clampSidebarWidth(c.in); got != c.want {
			t.Errorf("clampSidebarWidth(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	s := newTestShell(ShellDeps{})
	if got := s.sidebarWidthNow(); got != 232 {
		t.Fatalf("默认侧栏宽 = %v, want 232", got)
	}
	s.sidebarCollapsed = true
	if got := s.sidebarWidthNow(); got != 64 {
		t.Fatalf("折叠侧栏宽 = %v, want 64", got)
	}
}
