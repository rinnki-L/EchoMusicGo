package ui

// 心象（Cadenza）皮肤渲染冒烟：正常/空歌词/长句/窄窗/中英混排/翻译行
// 各出一帧，保证能构建、不 panic；并验证排版缓存命中与否的触发条件。

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func cadenzaTestShell(t *testing.T) *Shell {
	t.Helper()
	s, _ := npTestShell(t, ShellDeps{})
	s.npSkin = "cadenza"
	s.npSkinPick = npSkinIndex("cadenza")
	s.npOpen = true
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	return s
}

func TestNpCadenzaRenderStates(t *testing.T) {
	longLine := strings.Repeat("长句会把字块撑开需要自动换行并保持画面层次", 8)
	cases := []struct {
		name  string
		w, h  int
		doc   *LyricDoc
		pos   time.Duration
		check string
	}{
		{
			name: "normal", w: 1100, h: 720, pos: 6 * time.Second,
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "故事的小黄花"},
				{At: 5 * time.Second, Text: "从出生那年就飘着"},
				{At: 10 * time.Second, Text: "童年的荡秋千"},
			}},
			check: "从出生那年就飘着",
		},
		{
			name: "empty", w: 1100, h: 720, pos: 3 * time.Second,
			doc:   &LyricDoc{},
			check: "暂无歌词",
		},
		{
			name: "long", w: 1100, h: 720, pos: 3 * time.Second,
			doc:   &LyricDoc{Lines: []LyricLine{{At: 0, Text: longLine}, {At: 30 * time.Second, Text: "下一句"}}},
			check: "长句会把字块撑开",
		},
		{
			name: "narrow", w: 480, h: 640, pos: 6 * time.Second,
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "故事的小黄花"},
				{At: 5 * time.Second, Text: "从出生那年就飘着"},
				{At: 10 * time.Second, Text: "童年的荡秋千"},
			}},
			check: "从出生那年就飘着",
		},
		{
			name: "mixed", w: 1000, h: 700, pos: 2 * time.Second,
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "We were dancing 在霓虹的街角 tonight"},
				{At: 8 * time.Second, Text: "下一句中文"},
			}},
			check: "We were dancing",
		},
		{
			name: "word timed", w: 1000, h: 700, pos: 2 * time.Second,
			doc: &LyricDoc{Lines: []LyricLine{{
				At: 0, Text: "逐字点亮的歌词",
				Words: []LyricWord{
					{At: 0, Duration: time.Second, Text: "逐字"},
					{At: time.Second, Duration: time.Second, Text: "点亮"},
					{At: 2 * time.Second, Duration: time.Second, Text: "的歌词"},
				},
			}}},
			check: "逐字点亮的歌词",
		},
		{
			name: "translation", w: 1100, h: 720, pos: 6 * time.Second,
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "故事的小黄花"},
				{At: 5 * time.Second, Text: "从出生那年就飘着", Translation: "这一句的译文用来验证副行"},
				{At: 10 * time.Second, Text: "童年的荡秋千"},
			}},
			check: "这一句的译文用来验证副行",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := cadenzaTestShell(t)
			s.lyricDoc = tc.doc
			if p, ok := s.player.(*fakeAnalysisPlayer); ok {
				p.pos = tc.pos
			}
			tt := ui.NewTester(ShellView(s), tc.w, tc.h)
			tt.Frame()
			img := tt.Image()
			if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
				t.Fatalf("%s 心象皮肤帧为空", tc.name)
			}
			if !tt.HasText(tc.check) {
				t.Fatalf("%s 未显示 %q：%q", tc.name, tc.check, tt.Texts())
			}
			if s.npCadenza.ok {
				spot := s.npCadenza.plan.Hero.Spot
				if !spot.Visible || spot.X < 0 || spot.Y < 0 ||
					spot.X+spot.W > float32(tc.w)+1 || spot.Y+spot.H > float32(tc.h)+1 {
					t.Fatalf("%s 当前句字块越界：spot=%+v window=%dx%d", tc.name, spot, tc.w, tc.h)
				}
			}
		})
	}
}

func TestNpCadenzaMinimumWindowContextVisible(t *testing.T) {
	for _, size := range [][2]int{{640, 480}, {720, 480}} {
		w, h := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
			s := cadenzaTestShell(t)
			s.lyricDoc = &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "故事的小黄花"},
				{At: 4 * time.Second, Text: "从出生那年就飘着"},
				{At: 9 * time.Second, Text: "童年的荡秋千"},
			}}
			if p, ok := s.player.(*fakeAnalysisPlayer); ok {
				p.pos = 5 * time.Second
			}
			tt := ui.NewTester(ShellView(s), w, h)
			tt.Frame()
			if !s.npCadenza.ok {
				t.Fatal("未生成心象排版计划")
			}
			visible := 0
			hero := s.npCadenza.plan.Hero.Spot
			for i := range s.npCadenza.plan.Frags {
				f := &s.npCadenza.plan.Frags[i]
				if !f.Spot.Visible {
					continue
				}
				visible++
				if cadenzaOverlaps(f.Spot, hero, 0) {
					t.Fatalf("%dx%d 上下文碎片压住当前句：frag=%+v hero=%+v", w, h, f.Spot, hero)
				}
			}
			if visible == 0 {
				t.Fatalf("%dx%d 下上下文碎片 0 可见：plan=%+v", w, h, s.npCadenza.plan.Frags)
			}
			if !tt.HasText("从出生那年就飘着") {
				t.Fatalf("%dx%d 当前句未显示：%q", w, h, tt.Texts())
			}
		})
	}
}

func TestCadenzaPlanCacheReuseAndInvalidate(t *testing.T) {
	s := cadenzaTestShell(t)
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "第一句"},
		{At: 3 * time.Second, Text: "第二句"},
	}}
	var firstSpot cadenzaSpot
	var firstText string
	tt := ui.NewTester(func(c *ui.Context) {
		s.npCadenzaPane(c, 4*time.Second, ui.Hex("#3D7BD9"), 900, 650, ui.Hex("#ffffff"))
	}, 900, 650)
	tt.Frame()
	firstSpot = s.npCadenza.plan.Hero.Spot
	firstText = s.npCadenza.plan.Hero.Text
	if !s.npCadenza.ok {
		t.Fatal("首次渲染后应写入排版缓存")
	}
	if !tt.HasText("第二句") {
		t.Fatalf("当前句未显示：%q", tt.Texts())
	}
	// 同一输入第二次渲染：不应重建（key 不变）。
	key := s.npCadenza.key
	tt.Frame()
	if s.npCadenza.key != key || s.npCadenza.plan.Hero.Spot != firstSpot || s.npCadenza.plan.Hero.Text != firstText {
		t.Fatal("相同输入不应重建排版")
	}
	// 同长度换字：hash 键应失效并重建。
	s.lyricDoc.Lines[1].Text = "第三句"
	tt.Frame()
	if s.npCadenza.plan.Hero.Text != "第三句" {
		t.Fatalf("同长度换字后缓存未失效：%q", s.npCadenza.plan.Hero.Text)
	}
	// 字体族变化也要失效（测量宽度会变）。
	oldFont := appFontFamily
	appFontFamily = "Cadenza Test Font"
	tt.Frame()
	if s.npCadenza.key.Font != "Cadenza Test Font" {
		t.Fatalf("缓存键未记录 appFontFamily：%+v", s.npCadenza.key)
	}
	appFontFamily = oldFont
	// 逐字片段内容/时间变化也要失效。
	s.lyricDoc.Lines[1].Words = []LyricWord{{At: time.Second, Duration: time.Second, Text: "第三句"}}
	tt.Frame()
	if s.npCadenza.key.WordCount != 1 || s.npCadenza.key.WordsSig == 0 {
		t.Fatalf("缓存键未记录逐字片段：%+v", s.npCadenza.key)
	}
}

func TestNpSkinCadenzaRegistered(t *testing.T) {
	if got := normalizeNpSkin("cadenza"); got != "cadenza" {
		t.Fatalf("cadenza 未注册：normalize=%q", got)
	}
	// 集成顺序把米偌排在心象前，心象留在新皮肤末尾；回环稍后可插在两者之间。
	if miro, cadenza := npSkinIndex("miro"), npSkinIndex("cadenza"); cadenza <= miro || cadenza != len(npSkins)-1 {
		t.Fatalf("cadenza 应排在米偌之后且位于列表末尾：miro=%d cadenza=%d", miro, cadenza)
	}
	if npSkinLabel("cadenza") != "心象" {
		t.Fatalf("cadenza 标签 = %q", npSkinLabel("cadenza"))
	}
}
