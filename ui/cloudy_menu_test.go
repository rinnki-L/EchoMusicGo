package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCloudyMenuOpensAndChooses(t *testing.T) {
	s := newTestShell(ShellDeps{})
	done := false
	s.openCloudyMenu(20, 20, []cloudyMenuItem{
		{Label: "测试项", Do: func() { done = true }},
	})
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("测试项") {
		t.Fatal("菜单项未显示")
	}
	if err := tt.Click("测试项"); err != nil {
		t.Fatalf("点击菜单项失败: %v", err)
	}
	if !done {
		t.Fatal("菜单项回调未执行")
	}
	if s.menu.open {
		t.Fatal("选择后菜单应关闭")
	}
}

func TestNoticeShowsCloudyToast(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.notice = "测试提示"
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("测试提示") {
		t.Fatal("notice 未作为 toast 显示")
	}
	// 同一帧/下一帧不应重复 AddToast。
	before := s.noticeToasted
	tt.Frame()
	if s.noticeToasted != before {
		t.Fatalf("重复 add toast：%q -> %q", before, s.noticeToasted)
	}
}
