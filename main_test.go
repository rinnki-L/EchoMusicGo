package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The view runs without a window in tests. M0 只断言占位 view 渲染出标题；
// 交互测试由 M5 重写 view 时补齐。
func TestView(t *testing.T) {
	a := &app{title: "echo-music-go"}
	tt := ui.NewTester(a.view, 480, 360)
	if !tt.HasText("echo-music-go") {
		t.Errorf("placeholder title missing, texts %q", tt.Texts())
	}
	if !tt.HasText("M0") {
		t.Errorf("placeholder note missing, texts %q", tt.Texts())
	}
}
