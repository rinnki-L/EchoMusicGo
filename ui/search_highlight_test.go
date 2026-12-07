package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// highlightSpans 必须只给命中子串上强调色：拼接回原文不变，强调色片段恰好
// 是关键词出现的位置，其余都是正文色。
func TestHighlightSpansOnlyMarksMatches(t *testing.T) {
	base := ui.RGBA(1, 1, 1, 1)
	accent := ui.RGBA(2, 2, 2, 2)

	cases := []struct {
		name    string
		text    string
		keyword string
		// wantAccent 是按顺序应当染强调色的片段文本。
		wantAccent []string
	}{
		{"整段命中", "杀死那个石家庄人", "杀死那个石家庄人", []string{"杀死那个石家庄人"}},
		{"子串命中保留其余", "杀死那个石家庄人 (Live)", "杀死那个石家庄人", []string{"杀死那个石家庄人"}},
		{"中间命中", "翻唱 晴天 现场", "晴天", []string{"晴天"}},
		{"多次命中", "晴天·晴天", "晴天", []string{"晴天", "晴天"}},
		{"大小写不敏感", "Hello World", "hello", []string{"Hello"}},
		{"无命中", "秦皇岛", "杀死那个石家庄人", nil},
		{"空关键词", "晴天", "", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spans := highlightSpans(tc.text, tc.keyword, base, accent)
			var got strings.Builder
			var accented []string
			for _, sp := range spans {
				got.WriteString(sp.Text)
				if sp.Color == accent {
					accented = append(accented, sp.Text)
				}
			}
			if got.String() != tc.text {
				t.Fatalf("拼接后 %q != 原文 %q", got.String(), tc.text)
			}
			if len(accented) != len(tc.wantAccent) {
				t.Fatalf("强调片段 = %v，期望 %v", accented, tc.wantAccent)
			}
			for i := range accented {
				if accented[i] != tc.wantAccent[i] {
					t.Fatalf("第 %d 个强调片段 = %q，期望 %q", i, accented[i], tc.wantAccent[i])
				}
			}
		})
	}
}
