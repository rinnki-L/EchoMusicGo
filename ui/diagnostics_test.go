package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/internal/version"
)

func TestSettingsAboutAndDiagnosticsSection(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	for _, want := range []string{
		"关于", version.Display(), "许可证", "AGPL-3.0（协议层 GPL-3.0 衍生）",
		"诊断", "不会自动上传", "导出诊断包", "崩溃记录",
	} {
		if !tt.HasText(want) {
			t.Errorf("设置页缺少 %q", want)
		}
	}
}

func TestBriefTextKeepsFirstLine(t *testing.T) {
	got := briefText("第一行细节\n第二行堆栈")
	if got != "第一行细节" {
		t.Fatalf("briefText=%q", got)
	}
	if got := briefText("abc\nstack"); got != "abc" {
		t.Fatalf("briefText=%q", got)
	}
}
