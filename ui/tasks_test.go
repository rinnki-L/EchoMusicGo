package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTasksUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageTasks
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("未接入任务中心服务") {
		t.Fatal("缺依赖应显示未接入")
	}
}

func TestTasksRenderAllStates(t *testing.T) {
	rows := []TaskRow{
		{ID: 1, Kind: "playlist_import", Title: "导入进行中", Status: TaskRunning,
			Done: 2, Total: 5, HasTotal: true, Cancelable: true, Message: "处理中"},
		{ID: 2, Kind: "playlist_import", Title: "导入失败", Status: TaskFailed,
			Err: "网络请求失败", Retryable: true},
		{ID: 3, Kind: "playlist_import", Title: "导入已取消", Status: TaskCanceled, Retryable: true},
		{ID: 4, Kind: "playlist_import", Title: "导入完成", Status: TaskSucceeded},
	}
	s := newTestShell(ShellDeps{Tasks: func() []TaskRow { return rows }})
	s.page = pageTasks
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, want := range []string{
		"进行中", "失败，可重试", "已取消", "已完成",
		"导入进行中", "导入失败", "导入已取消", "导入完成",
		"2/5", "失败原因：网络请求失败",
	} {
		if !tt.HasText(want) {
			t.Fatalf("任务中心缺少文本 %q", want)
		}
	}
}

func TestTasksEmptyState(t *testing.T) {
	s := newTestShell(ShellDeps{Tasks: func() []TaskRow { return nil }})
	s.page = pageTasks
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("暂无后台任务") {
		t.Fatal("无任务应显示空态")
	}
}

func TestTasksCancelAction(t *testing.T) {
	var canceled uint64
	rows := []TaskRow{{ID: 8, Title: "跑着的任务", Status: TaskRunning, Cancelable: true}}
	s := newTestShell(ShellDeps{
		Tasks:      func() []TaskRow { return rows },
		CancelTask: func(id uint64) { canceled = id },
	})
	s.page = pageTasks
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	if canceled != 8 {
		t.Fatalf("取消应作用于任务 8，实际 %d", canceled)
	}
}

func TestTasksRetryAction(t *testing.T) {
	var retried uint64
	rows := []TaskRow{{ID: 9, Title: "失败任务", Status: TaskFailed, Err: "boom", Retryable: true}}
	s := newTestShell(ShellDeps{
		Tasks:     func() []TaskRow { return rows },
		RetryTask: func(id uint64) { retried = id },
	})
	s.page = pageTasks
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("点击重试失败: %v", err)
	}
	if retried != 9 {
		t.Fatalf("重试应作用于任务 9，实际 %d", retried)
	}
}

func TestTasksRemoveAction(t *testing.T) {
	var removed uint64
	rows := []TaskRow{{ID: 10, Title: "完成任务", Status: TaskSucceeded}}
	s := newTestShell(ShellDeps{
		Tasks:      func() []TaskRow { return rows },
		RemoveTask: func(id uint64) { removed = id },
	})
	s.page = pageTasks
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("移除"); err != nil {
		t.Fatalf("点击移除失败: %v", err)
	}
	if removed != 10 {
		t.Fatalf("移除应作用于任务 10，实际 %d", removed)
	}
}

func TestStartImportTaskValidationAndStart(t *testing.T) {
	var started string
	s := newTestShell(ShellDeps{
		StartImportTask: func(url string) uint64 {
			started = url
			return 77
		},
	})
	s.loggedIn = true

	s.taskImportURL = ""
	s.startImportTask()
	if s.notice == "" || started != "" {
		t.Fatalf("空链接不应发起导入: notice=%q started=%q", s.notice, started)
	}

	s.taskImportURL = "http://x"
	s.startImportTask()
	if started != "" {
		t.Fatalf("非 https 链接不应发起导入: %q", started)
	}

	s.taskImportURL = "https://music.kugou.com/playlist/1"
	s.startImportTask()
	if started != "https://music.kugou.com/playlist/1" {
		t.Fatalf("合法链接应发起导入: %q", started)
	}
	if s.taskImportURL != "" {
		t.Fatalf("发起后应清空输入: %q", s.taskImportURL)
	}
}
