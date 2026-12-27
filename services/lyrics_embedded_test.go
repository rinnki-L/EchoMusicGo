package services

import (
	"testing"
	"time"
)

// 内嵌/LRC 双语解析用例，输入与预期取自上游
// tests/fixtures/lyrics/parser-conformance.json 的 embedded-lrc-* 与
// document-yrc-* 案例。差异：本仓库把 [offset:] 折进绝对时间、不暴露
// duration/romanization_segments，故预期相应调整（offset 加到每个 At 上）。
type embeddedLine struct {
	at   time.Duration
	text string
	tr   string
	rom  string
	nW   int // 逐字片段数量
}

func TestDecodeEmbeddedLyrics(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []embeddedLine
		sync  bool
	}{
		{
			name:  "重复同文不配对",
			input: "[00:01]Echo\n[00:01]Echo\n[00:03]Again\n[00:03]Again",
			want: []embeddedLine{
				{1000 * time.Millisecond, "Echo", "", "", 0},
				{1000 * time.Millisecond, "Echo", "", "", 0},
				{3000 * time.Millisecond, "Again", "", "", 0},
				{3000 * time.Millisecond, "Again", "", "", 0},
			},
			sync: true,
		},
		{
			name:  "零星配对不触发整段配对",
			input: "[00:01]One\n[00:01]一\n[00:03]Two\n[00:05]Three\n[00:07]Four",
			want: []embeddedLine{
				{1000 * time.Millisecond, "One", "", "", 0},
				{1000 * time.Millisecond, "一", "", "", 0},
				{3000 * time.Millisecond, "Two", "", "", 0},
				{5000 * time.Millisecond, "Three", "", "", 0},
				{7000 * time.Millisecond, "Four", "", "", 0},
			},
			sync: true,
		},
		{
			name:  "同时间戳双行配对为翻译",
			input: "[00:01]One\n[00:01]一\n[00:03]Two\n[00:03]二\n[00:05]Keep\n[00:05]\n[00:05]New primary",
			want: []embeddedLine{
				{1000 * time.Millisecond, "One", "一", "", 0},
				{3000 * time.Millisecond, "Two", "二", "", 0},
				{5000 * time.Millisecond, "Keep", "", "", 0},
				{5000 * time.Millisecond, "New primary", "", "", 0},
			},
			sync: true,
		},
		{
			name:  "非连续配对与增强标签空行",
			input: "[00:10.00]原词一\n[00:10.00]<00:10.00>\n[00:10.10]原词二\n[00:20.00]原词三\n[00:20.00]译文三\n[00:30.00]原词四\n[00:30.00]译文四",
			want: []embeddedLine{
				{10000 * time.Millisecond, "原词一", "", "", 0},
				{10100 * time.Millisecond, "原词二", "", "", 0},
				{20000 * time.Millisecond, "原词三", "译文三", "", 0},
				{30000 * time.Millisecond, "原词四", "译文四", "", 0},
			},
			sync: true,
		},
		{
			name:  "增强逐字标签",
			input: "[00:01]prefix<00:02>one<00:03>",
			want: []embeddedLine{
				{1000 * time.Millisecond, "prefixone", "", "", 2},
			},
			sync: true,
		},
		{
			name:  "KRC 行混排无标签",
			input: "[1000,2000]无逐字标签",
			want: []embeddedLine{
				{1000 * time.Millisecond, "无逐字标签", "", "", 0},
			},
			sync: true,
		},
		{
			name:  "KRC 行混排带标签",
			input: "[1000,500]<0,250,0>内嵌<250,250,0>歌词",
			want: []embeddedLine{
				{1000 * time.Millisecond, "内嵌歌词", "", "", 2},
			},
			sync: true,
		},
		{
			name:  "offset 折进多时间戳行",
			input: "\ufeff[ti:内嵌]\n[offset:120]\n[00:01.00][00:03.50]第一行\n[00:05.00]第二行",
			want: []embeddedLine{
				{1120 * time.Millisecond, "第一行", "", "", 0},
				{3620 * time.Millisecond, "第一行", "", "", 0},
				{5120 * time.Millisecond, "第二行", "", "", 0},
			},
			sync: true,
		},
		{
			name:  "无时间轴退回纯文本",
			input: "[ar:Artist]\n第一行\nSecond line",
			want: []embeddedLine{
				{0, "第一行", "", "", 0},
				{0, "Second line", "", "", 0},
			},
			sync: false,
		},
		{
			name:  "language 标签提供翻译与罗马音",
			input: "[language:eyJjb250ZW50IjpbeyJ0eXBlIjoxLCJseXJpY0NvbnRlbnQiOltbIkhlbGxvIl0sWyJHb29kYnllIl1dfSx7InR5cGUiOjAsImx5cmljQ29udGVudCI6W1sibmkiLCJoYW8iXSxbImJ5ZSJdXX1dfQ==]\n[offset:120]\n[00:05][00:01]<00:05>你<00:05.50>好<00:06>\n[00:03]Bye",
			want: []embeddedLine{
				{1120 * time.Millisecond, "你好", "Hello", "nihao", 2},
				{3120 * time.Millisecond, "Bye", "Goodbye", "bye", 0},
				{5120 * time.Millisecond, "你好", "Hello", "nihao", 2},
			},
			sync: true,
		},
		{
			name:  "language 标签 + KRC 混排",
			input: "[language:eyJjb250ZW50IjpbeyJ0eXBlIjoxLCJseXJpY0NvbnRlbnQiOltbIkhlbGxvIl0sWyJHb29kYnllIl1dfSx7InR5cGUiOjAsImx5cmljQ29udGVudCI6W1sibmkiLCJoYW8iXSxbImJ5ZSJdXX1dfQ==]\n[00:05][00:01]LRC\n[3000,500]<0,500,0>KRC",
			want: []embeddedLine{
				{1000 * time.Millisecond, "LRC", "Hello", "nihao", 0},
				{3000 * time.Millisecond, "KRC", "Goodbye", "bye", 1},
				{5000 * time.Millisecond, "LRC", "Hello", "nihao", 0},
			},
			sync: true,
		},
		{
			name:  "多时间戳双行逐点配对",
			input: "[00:01][00:11]Hello\n[00:01.04][00:11.04]你好\n[00:03][00:13]Goodbye\n[00:03][00:13]再见",
			want: []embeddedLine{
				{1000 * time.Millisecond, "Hello", "你好", "", 0},
				{3000 * time.Millisecond, "Goodbye", "再见", "", 0},
				{11000 * time.Millisecond, "Hello", "你好", "", 0},
				{13000 * time.Millisecond, "Goodbye", "再见", "", 0},
			},
			sync: true,
		},
		{
			name:  "多时间戳增强逐字展开",
			input: "[00:01][00:05]prefix<00:02>word<00:03>",
			want: []embeddedLine{
				{1000 * time.Millisecond, "prefixword", "", "", 2},
				{5000 * time.Millisecond, "prefixword", "", "", 2},
			},
			sync: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := DecodeEmbeddedLyrics(tc.input)
			if err != nil {
				t.Fatalf("解码失败: %v", err)
			}
			if doc.Synced != tc.sync {
				t.Fatalf("Synced=%v，期望 %v", doc.Synced, tc.sync)
			}
			if len(doc.Lines) != len(tc.want) {
				t.Fatalf("行数=%d，期望 %d：%+v", len(doc.Lines), len(tc.want), doc.Lines)
			}
			for i, w := range tc.want {
				got := doc.Lines[i]
				if got.At != w.at || got.Text != w.text || got.Translation != w.tr || got.Romanization != w.rom {
					t.Errorf("line[%d]=@%v %q tr=%q rom=%q，期望 @%v %q tr=%q rom=%q",
						i, got.At, got.Text, got.Translation, got.Romanization, w.at, w.text, w.tr, w.rom)
				}
				if len(got.Words) != w.nW {
					t.Errorf("line[%d] 逐字片段=%d，期望 %d：%+v", i, len(got.Words), w.nW, got.Words)
				}
			}
		})
	}
}

// 内嵌 TTML 走 TTML 解析（这里给最小合法 TTML，验证分派）。
func TestDecodeEmbeddedLyricsTTMLDispatch(t *testing.T) {
	doc, err := DecodeEmbeddedLyrics(`<?xml version="1.0"?><tt xmlns="http://www.w3.org/ns/ttml"><body><div><p begin="0s" end="1s">hi</p></div></body></tt>`)
	if err != nil {
		t.Fatalf("TTML 分派失败: %v", err)
	}
	if !doc.Synced || len(doc.Lines) != 1 || doc.Lines[0].Text != "hi" {
		t.Fatalf("doc=%+v", doc)
	}
}
