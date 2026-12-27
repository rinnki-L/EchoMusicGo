package services

import (
	"testing"
	"time"
)

// parseYRC 的逐字解析对齐 LyricParser.cpp:481-534 的 yrc()：
// 行头 [start,dur]、圆括号 (start,dur,flag) 逐字标签且 start 为绝对时间、
// 首标签前文本作为前缀片段。本仓库把 [offset:] 折进绝对时间。
func TestDecodeYRC(t *testing.T) {
	// 对齐 fixture document-yrc-27（offset 折进时间：1000+150、标签 1000+150…）。
	raw := "[offset:150]\n[1000,2000](1000,500,0)你 (1500,1500,0)好（字）"
	doc, err := DecodeLyrics("yrc", "text", raw)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Synced || len(doc.Lines) != 1 {
		t.Fatalf("doc=%+v", doc)
	}
	line := doc.Lines[0]
	if line.At != 1150*time.Millisecond {
		t.Fatalf("line.At=%v，期望 1150ms", line.At)
	}
	if line.Text != "你 好（字）" {
		t.Fatalf("line.Text=%q", line.Text)
	}
	want := []LyricWord{
		{At: 1150 * time.Millisecond, Duration: 500 * time.Millisecond, Text: "你 "},
		{At: 1650 * time.Millisecond, Duration: 1500 * time.Millisecond, Text: "好（字）"},
	}
	if len(line.Words) != len(want) {
		t.Fatalf("words=%+v", line.Words)
	}
	for i, w := range want {
		if line.Words[i] != w {
			t.Errorf("word[%d]=%+v，期望 %+v", i, line.Words[i], w)
		}
	}
}

// 首标签前有非空白文本时，作为起始=行头、时长 0 的前导片段。
func TestDecodeYRCPreamble(t *testing.T) {
	doc, err := DecodeLyrics("yrc", "text", "[1000,500]pre(1200,100,0)word")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 {
		t.Fatalf("lines=%+v", doc.Lines)
	}
	line := doc.Lines[0]
	if line.At != 1000*time.Millisecond || line.Text != "preword" {
		t.Fatalf("line=%+v", line)
	}
	if len(line.Words) != 2 ||
		line.Words[0] != (LyricWord{At: 1000 * time.Millisecond, Duration: 0, Text: "pre"}) ||
		line.Words[1] != (LyricWord{At: 1200 * time.Millisecond, Duration: 100 * time.Millisecond, Text: "word"}) {
		t.Fatalf("words=%+v", line.Words)
	}
}

// 没有逐字标签的行退回整行文本（不产生片段）；全角括号不算标签。
func TestDecodeYRCWithoutTags(t *testing.T) {
	doc, err := DecodeLyrics("yrc", "text", "[1000,500]纯文本（不是标签）")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 || doc.Lines[0].Text != "纯文本（不是标签）" || doc.Lines[0].Words != nil {
		t.Fatalf("doc=%+v", doc)
	}
}

// 多行按起始时间稳定排序。
func TestDecodeYRCSorts(t *testing.T) {
	raw := "[3000,100](3000,100,0)b\n[1000,100](1000,100,0)a"
	doc, err := DecodeLyrics("yrc", "text", raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 2 || doc.Lines[0].Text != "a" || doc.Lines[1].Text != "b" {
		t.Fatalf("lines=%+v", doc.Lines)
	}
}
