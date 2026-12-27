package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func copyTestDoc() *LyricDoc {
	return &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "第一行", Translation: "line one"},
		{At: 10 * time.Second, Text: "第二行", Translation: "line two", Romanization: "di er hang"},
		{At: 20 * time.Second, Text: "第三行"},
	}}
}

// 单行复制包含译文与音译，各占一行、跳过空字段。
func TestLyricLineCopyText(t *testing.T) {
	line := LyricLine{Text: "原文", Translation: "译文", Romanization: "roman"}
	if got := lyricLineCopyText(line); got != "原文\n译文\nroman" {
		t.Fatalf("含译文音译=%q", got)
	}
	if got := lyricLineCopyText(LyricLine{Text: "只有原文"}); got != "只有原文" {
		t.Fatalf("纯原文=%q", got)
	}
	if got := lyricLineCopyText(LyricLine{}); got != "" {
		t.Fatalf("空行=%q", got)
	}
}

func TestLyricLinesCopyTextRange(t *testing.T) {
	lines := copyTestDoc().Lines
	got := lyricLinesCopyText(lines, 0, 1)
	want := "第一行\nline one\n第二行\nline two\ndi er hang"
	if got != want {
		t.Fatalf("区间复制=%q，期望 %q", got, want)
	}
	// 越界收敛。
	if got := lyricLinesCopyText(lines, -5, 99); !strings.Contains(got, "第三行") {
		t.Fatalf("越界收敛失败：%q", got)
	}
	if got := lyricLinesCopyText(nil, 0, 1); got != "" {
		t.Fatalf("空文档=%q", got)
	}
}

func TestCopyCurrentLyric(t *testing.T) {
	var copied string
	fp := &fakePlayer{pos: 12 * time.Second}
	s := newTestShell(ShellDeps{
		Player:   fp,
		CopyText: func(text string) error { copied = text; return nil },
	})
	s.player = fp
	s.lyricDoc = copyTestDoc()

	s.copyCurrentLyric()
	if !strings.Contains(s.notice, "已复制当前行") {
		t.Fatalf("成功提示=%q", s.notice)
	}
	if copied != "第二行\nline two\ndi er hang" {
		t.Fatalf("复制内容=%q", copied)
	}
}

func TestCopyAllLyric(t *testing.T) {
	var copied string
	s := newTestShell(ShellDeps{CopyText: func(text string) error { copied = text; return nil }})
	s.lyricDoc = copyTestDoc()
	s.copyAllLyric()
	if !strings.HasPrefix(copied, "第一行") || !strings.Contains(copied, "第三行") {
		t.Fatalf("全部复制=%q", copied)
	}
}

func TestCopySelectionShift(t *testing.T) {
	var copied string
	s := newTestShell(ShellDeps{CopyText: func(text string) error { copied = text; return nil }})
	s.lyricDoc = copyTestDoc()

	// 无选择时提示先选。
	s.copySelectedLyric()
	if !strings.Contains(s.notice, "先按住 Shift") {
		t.Fatalf("无选择提示=%q", s.notice)
	}

	// 单击锚定第 0 行，Shift 扩展到第 2 行。
	s.selectLyricRow(0, 0)
	s.selectLyricRow(2, ui.Shift)
	if lo, hi, ok := s.lyricSelection(); !ok || lo != 0 || hi != 2 {
		t.Fatalf("选区=%d..%d ok=%v", lo, hi, ok)
	}
	s.copySelectedLyric()
	if !strings.Contains(copied, "第一行") || !strings.Contains(copied, "第三行") {
		t.Fatalf("所选复制=%q", copied)
	}
	if !strings.Contains(s.notice, "已复制所选歌词") {
		t.Fatalf("所选成功提示=%q", s.notice)
	}
}

func TestCopyFailureAndUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{CopyText: func(text string) error { return errors.New("clipboard boom") }})
	s.lyricDoc = copyTestDoc()
	s.copyAllLyric()
	if !strings.Contains(s.notice, "复制失败") {
		t.Fatalf("失败提示=%q", s.notice)
	}

	s2 := newTestShell(ShellDeps{})
	s2.lyricDoc = copyTestDoc()
	s2.copyAllLyric()
	if !strings.Contains(s2.notice, "未接入剪贴板") {
		t.Fatalf("未接线提示=%q", s2.notice)
	}
}
