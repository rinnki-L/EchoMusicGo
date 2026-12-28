package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestFumeSkinRendersStates 验证「浮名」在正常、空歌词、长句、窄窗、中英混排
// 与翻译行下都能构建并出帧。文章正文由 Painter 绘制，不进 Tester 的 label
// 表，所以只对页眉/空态文案做文本断言，画面用帧尺寸兜底。
func TestFumeSkinRendersStates(t *testing.T) {
	cases := []struct {
		name string
		w, h int
		doc  *LyricDoc
		pos  time.Duration
		want string
	}{
		{
			name: "normal", w: 1100, h: 720, pos: 32 * time.Second, want: "浮名",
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
			name: "long", w: 1100, h: 720, pos: 2 * time.Second, want: "浮名",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: strings.Repeat("这是一句很长的歌词用来验证文章自动换行和字号收缩", 5)},
			}},
		},
		{
			name: "narrowMixed", w: 520, h: 720, pos: 2 * time.Second, want: "浮名",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "We are the champions 我们一起唱到天亮"},
			}},
		},
		{
			name: "translation", w: 1100, h: 720, pos: 2 * time.Second, want: "浮名",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "夜空中最亮的星", Translation: "The brightest star in the night sky", Romanization: "Ye kong zhong zui liang de xing"},
				{At: 8 * time.Second, Text: "请指引我靠近你"},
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
			s.npSkin = "fume"
			s.npSkinPick = npSkinIndex("fume")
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

func TestFumeLayoutCacheReused(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: fumeTestLines(10)}
	s.npSkin = "fume"
	s.npSkinPick = npSkinIndex("fume")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	first := s.npFume.key
	if len(s.npFume.article.Blocks) == 0 {
		t.Fatalf("文章未生成：%+v", s.npFume.article)
	}
	if !s.npFume.cam.Init {
		t.Fatal("镜头未初始化")
	}
	tt.Frame()
	if s.npFume.key != first {
		t.Fatalf("同一句/尺寸不应重排：%+v -> %+v", first, s.npFume.key)
	}
}
