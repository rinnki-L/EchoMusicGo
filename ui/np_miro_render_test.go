package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestMiroSkinRendersStates 验证米偌皮肤在正常、空歌词、长歌词、窄窗、中英混排
// 与翻译行下都能构建并出帧；纯绘制文字不进 Tester 的 label 表，所以只对
// 页眉/空态文案做文本断言，画面本身用帧尺寸兜底。
func TestMiroSkinRendersStates(t *testing.T) {
	cases := []struct {
		name string
		w, h int
		doc  *LyricDoc
		pos  time.Duration
		want string
	}{
		{
			name: "normal", w: 1100, h: 720, pos: 32 * time.Second, want: "米偌",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "故事的小黄花"},
				{At: 5 * time.Second, Text: "从出生那年就飘着"},
				{At: 10 * time.Second, Text: "童年的荡秋千"},
			}},
		},
		{
			name: "empty", w: 1100, h: 720, pos: 0, want: "暂无歌词",
			doc: &LyricDoc{},
		},
		{
			name: "long", w: 1100, h: 720, pos: 2 * time.Second, want: "米偌",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: strings.Repeat("这是一句很长的歌词用来验证纸面自动换行和字号收缩", 5)},
			}},
		},
		{
			name: "narrowMixed", w: 520, h: 720, pos: 2 * time.Second, want: "米偌",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "We are the champions 我们一起唱到天亮"},
			}},
		},
		{
			name: "translation", w: 1100, h: 720, pos: 2 * time.Second, want: "米偌",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "夜空中最亮的星", Translation: "The brightest star in the night sky", Romanization: "Ye kong zhong zui liang de xing"},
			}},
		},
		{
			name: "blankLine", w: 1100, h: 720, pos: 0, want: "米偌",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "   "},
				{At: 3 * time.Second, Text: "下一句"},
			}},
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			s, _ := npTestShell(t, ShellDeps{})
			s.lyricsSongID = s.nowPlaying.ID
			s.lyricsState = stateLoaded
			s.lyricDoc = c.doc
			s.npTab = npTabStage
			s.npStageStyle = npRhythmIndex("miro")
			s.npOpen = true
			tt := ui.NewTester(ShellView(s), c.w, c.h)
			tt.Frame()
			tt.Frame()
			img := tt.Image()
			if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
				t.Fatalf("%s 皮肤帧为空", c.name)
			}
			if c.want != "" && !tt.HasText(c.want) {
				t.Fatalf("%s 缺少文本 %q：%q", c.name, c.want, tt.Texts())
			}
		})
	}
}

func TestMiroLayoutCacheReused(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	line := LyricLine{At: 0, Text: "缓存布局"}
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{line, {At: 20 * time.Second, Text: "下一句"}}}
	s.npTab = npTabStage
	s.npStageStyle = npRhythmIndex("miro")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	first := s.npMiro.layoutKey
	tt.Frame()
	if s.npMiro.layoutKey != first {
		t.Fatalf("同一句不应重建布局：%+v -> %+v", first, s.npMiro.layoutKey)
	}
	if s.npMiro.layout.Size <= 0 || len(s.npMiro.layout.Rows) == 0 {
		t.Fatalf("布局未生成：%+v", s.npMiro.layout)
	}
}

// TestMiroLongAuxBoundary 覆盖长上下文与长翻译在 1100×720 / 窄窗下的
// 排版预算：翻译块必须有上限，当前句不能被辅助文本挤出可视区。
func TestMiroLongAuxBoundary(t *testing.T) {
	longCtx := strings.Repeat("这是一句很长很长的上下文歌词，用来确认两行裁切", 4)
	longTrans := strings.Repeat("A deliberately long translation that should be capped instead of pushing the current line out of the card. ", 8)
	longRom := strings.Repeat("zhe shi yi ju hen chang de fan yi ", 12)
	cases := []struct {
		name string
		w, h int
		doc  *LyricDoc
		pos  time.Duration
	}{
		{
			name: "longContext1100", w: 1100, h: 720, pos: 12 * time.Second,
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: longCtx},
				{At: 5 * time.Second, Text: longCtx},
				{At: 10 * time.Second, Text: "当前句"},
				{At: 15 * time.Second, Text: longCtx},
				{At: 20 * time.Second, Text: longCtx},
			}},
		},
		{
			name: "longTranslation1100", w: 1100, h: 720, pos: 2 * time.Second,
			doc: &LyricDoc{Lines: []LyricLine{{
				At: 0, Text: "当前句", Translation: longTrans, Romanization: longRom,
			}}},
		},
		{
			name: "longTranslation520", w: 520, h: 720, pos: 2 * time.Second,
			doc: &LyricDoc{Lines: []LyricLine{{
				At: 0, Text: "当前句", Translation: longTrans, Romanization: longRom,
			}}},
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			s, p := npTestShell(t, ShellDeps{})
			p.pos = c.pos
			s.lyricsSongID = s.nowPlaying.ID
			s.lyricsState = stateLoaded
			s.lyricDoc = c.doc
			s.npTab = npTabStage
			s.npStageStyle = npRhythmIndex("miro")
			s.npOpen = true
			tt := ui.NewTester(ShellView(s), c.w, c.h)
			tt.Frame()
			cardH := max(float32(180), float32(c.h)-108)
			contentH := cardH - 58 - 116
			if s.npMiro.blockH <= 0 {
				t.Fatalf("当前句排版为空")
			}
			if s.npMiro.blockH > contentH {
				t.Fatalf("当前句块高 %.1f 超出内容区 %.1f", s.npMiro.blockH, contentH)
			}
			if c.name != "longContext1100" {
				return
			}
			if rect, ok := tt.Find(longCtx); ok && rect.H > 60 {
				t.Fatalf("长上下文高度 %.1f 超过两行上限", rect.H)
			}
		})
	}
}
