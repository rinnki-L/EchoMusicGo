package ui

// Now Playing 律动页的纯函数 helper 单测（不依赖 GPU/窗口）：缓动、弹簧、
// 逐词切分与时间合成。这些是舞台动画的数学底座，单独钉住避免空实现。

import (
	"testing"
	"time"
)

func TestNpStagePureHelpers(t *testing.T) {
	if stageClamp01(-1) != 0 || stageClamp01(2) != 1 || stageClamp01(0.5) != 0.5 {
		t.Fatal("stageClamp01 越界处理错误")
	}
	if got := stageLerp(0, 10, 0.5); got != 5 {
		t.Fatalf("stageLerp = %v, want 5", got)
	}
	if stageEaseOut(0) != 0 || stageEaseOut(1) != 1 {
		t.Fatal("stageEaseOut 端点错误")
	}
	if v := stageRandom(1.5, 2); v < 0 || v >= 1 {
		t.Fatalf("stageRandom 超出 [0,1)：%v", v)
	}
	if springStep(0) != 0 || springStep(1) <= 0 {
		t.Fatal("springStep 端点错误")
	}

	words := []LyricWord{
		{At: 0, Duration: time.Second, Text: "hello "},
		{At: time.Second, Duration: time.Second, Text: "world"},
		{At: 2 * time.Second, Duration: time.Second, Text: "!"},
	}
	if stageWordsLength(words) <= 0 {
		t.Fatal("stageWordsLength 应大于 0")
	}
	if !isStageMark(' ') || !isStageMark('，') || isStageMark('a') {
		t.Fatal("isStageMark 判定错误")
	}
	if units := stageUnits(words); len(units) == 0 {
		t.Fatal("stageUnits 应切出至少一段")
	}
	// 逐词分支。
	if got := npStageWords(LyricLine{At: 0, Words: words}, 3*time.Second); len(got) == 0 {
		t.Fatal("npStageWords 逐词分支为空")
	}
	// 纯文本分支：没有逐词片段时按字均分时间合成。
	if got := npStageWords(LyricLine{At: 0, Text: "纯文本歌词"}, 2*time.Second); len(got) == 0 {
		t.Fatal("npStageWords 纯文本分支为空")
	}
}

func TestSaveSidebarWidth(t *testing.T) {
	var got int
	s := newTestShell(ShellDeps{SaveSidebarWidth: func(w int) error { got = w; return nil }})
	s.sidebarWidth = 300
	s.saveSidebarWidth()
	if got != 300 {
		t.Fatalf("saveSidebarWidth 写盘值 = %d, want 300", got)
	}
	// nil 依赖不 panic。
	s2 := newTestShell(ShellDeps{})
	s2.sidebarWidth = 250
	s2.saveSidebarWidth()
}
