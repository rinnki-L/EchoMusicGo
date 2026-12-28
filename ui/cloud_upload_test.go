package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCloudUploadDialogStartsRealUpload(t *testing.T) {
	up := newUpdates()
	var gotPath, gotArtist string
	calls := 0
	s := newTestShell(ShellDeps{
		Update:               up.send,
		Login:                LoginDeps{CurrentUser: func() (string, bool) { return "tester", true }},
		CloudUploadSupported: func() bool { return true },
		CloudUpload: func(_ context.Context, path string, info CloudUploadFileInfo, progress func(CloudUploadProgress)) (*CloudUploadOutcome, error) {
			calls++
			gotPath, gotArtist = path, info.Artist
			progress(CloudUploadProgress{Stage: "part", Part: 1, Parts: 2, Sent: 512, Total: 1024})
			return &CloudUploadOutcome{}, nil
		},
	})
	s.page = pageCloud
	s.openCloudUpload()
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("上传到云盘") || !tt.HasText("选择音频文件") {
		t.Fatalf("对话框未渲染：%q", tt.Texts())
	}

	s.beginCloudUpload([]string{"/tmp/Artist - Song.mp3"})
	flushUntil(t, up, func() bool { return !s.cloudUpload.busy && s.cloudUpload.finished })
	tt.Frame()
	if calls != 1 || gotPath != "/tmp/Artist - Song.mp3" || gotArtist != "Artist" {
		t.Fatalf("upload calls=%d path=%q artist=%q", calls, gotPath, gotArtist)
	}
	if s.cloudUpload.success != 1 {
		t.Fatalf("upload state=%+v", s.cloudUpload)
	}
	if s.notice != "云盘上传完成：成功 1" {
		t.Fatalf("notice=%q", s.notice)
	}
	if !tt.HasText("上传完成：成功 1，失败 0，秒传 0") {
		t.Fatalf("完成态未渲染：%q", tt.Texts())
	}
}

func TestCloudUploadInstantNotDoubleCounted(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update:               up.send,
		Login:                LoginDeps{CurrentUser: func() (string, bool) { return "tester", true }},
		CloudUploadSupported: func() bool { return true },
		CloudUpload: func(_ context.Context, path string, _ CloudUploadFileInfo, progress func(CloudUploadProgress)) (*CloudUploadOutcome, error) {
			if path == "/tmp/instant.mp3" {
				progress(CloudUploadProgress{Stage: "add", Total: 1024, Instant: true})
				return &CloudUploadOutcome{Instant: true}, nil
			}
			progress(CloudUploadProgress{Stage: "part", Part: 1, Parts: 2, Sent: 512, Total: 1024})
			return &CloudUploadOutcome{}, nil
		},
	})
	s.beginCloudUpload([]string{"/tmp/instant.mp3", "/tmp/normal.mp3"})
	flushUntil(t, up, func() bool { return !s.cloudUpload.busy && s.cloudUpload.finished })
	if s.cloudUpload.success != 2 || s.cloudUpload.instant != 1 {
		t.Fatalf("秒传应只计一次: %+v", s.cloudUpload)
	}
	if s.cloudUpload.instantCurrent {
		t.Fatal("最后一个文件是普通上传，当前文件进度不应沿用秒传标记")
	}
	if p := cloudUploadPercent(CloudUploadProgress{Stage: "part", Sent: 512, Total: 1024}); p != 0.5 {
		t.Fatalf("普通文件进度=%v want 0.5", p)
	}
}

func TestCloudUploadDialogReportsFailure(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update:               up.send,
		Login:                LoginDeps{CurrentUser: func() (string, bool) { return "tester", true }},
		CloudUploadSupported: func() bool { return true },
		CloudUpload: func(_ context.Context, _ string, _ CloudUploadFileInfo, _ func(CloudUploadProgress)) (*CloudUploadOutcome, error) {
			return nil, context.DeadlineExceeded
		},
	})
	s.openCloudUpload()
	s.beginCloudUpload([]string{"/tmp/x.mp3"})
	flushUntil(t, up, func() bool { return !s.cloudUpload.busy && s.cloudUpload.finished })
	if s.cloudUpload.failed != 1 || s.cloudUpload.success != 0 || s.cloudUpload.errText == "" {
		t.Fatalf("failure state=%+v", s.cloudUpload)
	}
}

func TestCloudUploadUnsupportedNotice(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageCloud
	if s.cloudUploadAvailable() {
		t.Fatal("缺少依赖时不应报告可用")
	}
	s.openCloudUpload()
	if !s.cloudUpload.open {
		t.Fatal("对话框应可打开")
	}
	s.closeCloudUpload()
	if s.cloudUpload.open {
		t.Fatal("关闭后应复位")
	}
}
