package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsUpdateSectionShowsStatus(t *testing.T) {
	s := newTestShell(ShellDeps{
		UpdateStatus: func() UpdateStatus {
			return UpdateStatus{
				Enabled:   true,
				AutoCheck: true,
				Available: "0.3.0",
				LastCheck: time.Date(2026, 12, 9, 8, 30, 0, 0, time.Local),
			}
		},
	})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 2600)
	tt.Frame()

	for _, want := range []string{
		"更新", "自动检查更新", "启动后与每 24 小时查询 GitHub Releases",
		"自动下载并安装", "可用版本", "0.3.0",
		"检查更新", "上次检查 2026-12-09 08:30",
	} {
		if !tt.HasText(want) {
			t.Errorf("设置页缺少 %q", want)
		}
	}
}

func TestSettingsUpdateSectionDevBuildExplains(t *testing.T) {
	s := newTestShell(ShellDeps{
		UpdateStatus: func() UpdateStatus { return UpdateStatus{Enabled: false, AutoCheck: true} },
	})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 2600)
	tt.Frame()

	if tt.HasText("自动下载并安装") {
		t.Fatal("不能自更新的副本不应出现自动下载开关")
	}
	if !tt.HasText("当前副本不能自更新") {
		t.Fatal("不能自更新的副本应说明原因")
	}
	if !tt.HasText("还没有检查过") {
		t.Fatal("未检查过时应显示占位文案")
	}
}

func TestSettingsCheckUpdatesOpensWindow(t *testing.T) {
	calls := 0
	s := newTestShell(ShellDeps{
		UpdateStatus: func() UpdateStatus { return UpdateStatus{Enabled: true, AutoCheck: false} },
		CheckUpdates: func() { calls++ },
	})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 2600)
	tt.Frame()

	if err := tt.Click("立即检查"); err != nil {
		t.Fatalf("点击检查更新失败: %v", err)
	}
	tt.Frame()
	if calls != 1 {
		t.Fatalf("CheckUpdates 调用次数 = %d, want 1", calls)
	}
}

func TestSettingsAutoUpdateToggleSaves(t *testing.T) {
	saved := make(chan bool, 1)
	s := newTestShell(ShellDeps{
		UpdateStatus: func() UpdateStatus { return UpdateStatus{Enabled: true, AutoCheck: true} },
		SetAutoUpdate: func(on bool) error {
			saved <- on
			return nil
		},
	})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 2600)
	tt.Frame()

	if err := tt.Click("启动后与每 24 小时查询 GitHub Releases"); err != nil {
		t.Fatalf("点击自动检查开关失败: %v", err)
	}
	tt.Frame()
	select {
	case on := <-saved:
		if on {
			t.Fatal("从开启点击后应保存 false")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("点击后未调用 SetAutoUpdate")
	}
	if !strings.Contains(s.notice, "关闭自动检查更新") {
		t.Fatalf("提示不合格: %q", s.notice)
	}
}

func TestSettingsAutoUpdateSaveErrorReverts(t *testing.T) {
	s := newTestShell(ShellDeps{
		UpdateStatus:  func() UpdateStatus { return UpdateStatus{Enabled: true, AutoCheck: true} },
		SetAutoUpdate: func(bool) error { return errors.New("磁盘只读") },
	})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 2600)
	tt.Frame()

	if err := tt.Click("启动后与每 24 小时查询 GitHub Releases"); err != nil {
		t.Fatalf("点击自动检查开关失败: %v", err)
	}
	tt.Frame()
	if !s.autoUpdate {
		t.Fatal("保存失败后开关应回到开启")
	}
	if !strings.Contains(s.notice, "保存「自动检查更新」失败") {
		t.Fatalf("失败提示不合格: %q", s.notice)
	}
}
