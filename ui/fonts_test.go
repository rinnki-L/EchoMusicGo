package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFontLabelAndPicker(t *testing.T) {
	if got := fontLabel(""); got != "跟随系统" {
		t.Fatalf("空字体名 = %q, want 跟随系统", got)
	}
	if got := fontLabel("Noto Sans SC"); got != "Noto Sans SC" {
		t.Fatalf("字体名 = %q", got)
	}
	families := availableFontFamilies()
	if len(families) == 0 || families[0] != "" {
		t.Fatalf("字体列表应以默认项开头：%v", families[:min(3, len(families))])
	}

	s := newTestShell(ShellDeps{})
	s.openFontPicker()
	tt := ui.NewTester(ShellView(s), 800, 600)
	tt.Frame()
	if !tt.HasText("字体") {
		t.Fatalf("字体对话框未渲染：%q", tt.Texts())
	}
	s.closeFontPicker()
	if s.fontOpen {
		t.Fatal("字体对话框未关闭")
	}
}
