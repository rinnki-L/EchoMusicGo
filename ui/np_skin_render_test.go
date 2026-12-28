package ui

// 播放页皮肤渲染冒烟：十一款皮肤各出一帧，保证经典之外的新皮肤（封面歌词/照片墙/
// KTV/米偌/回环/心象/群唱/浮名/时计/镜台）能构建、不 panic（静态回退路径；视频真机由 dev 手验）。

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNowPlayingSkinsRender(t *testing.T) {
	for _, skin := range []string{"classic", "cover", "photoWall", "ktv", "miro", "claddagh", "cadenza", "cappella", "fume", "pendolo", "diorama"} {
		skin := skin
		t.Run(skin, func(t *testing.T) {
			s, _ := npTestShell(t, ShellDeps{})
			s.lyricsSongID = s.nowPlaying.ID
			s.lyricDoc = &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "故事的小黄花"},
				{At: 5 * 1e9, Text: "从出生那年就飘着"},
				{At: 10 * 1e9, Text: "童年的荡秋千"},
			}}
			s.npSkin = skin
			s.npSkinPick = npSkinIndex(skin)
			s.npOpen = true
			tt := ui.NewTester(ShellView(s), 1100, 720)
			tt.Frame()
			img := tt.Image()
			if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
				t.Fatalf("%s 皮肤帧为空", skin)
			}
		})
	}
}

// TestCladdaghRenderStates 覆盖回环皮肤的正常、空歌词、长歌词、窄窗口、
// 中英混排、翻译行，以及窄窗长句/长译文与最小窗口的边界。只钉「能构建、
// 不 panic、该出现的元素出现、不压到底部控件」，环形字素的几何由
// np_claddagh_test.go 的纯函数单测负责。
func TestCladdaghRenderStates(t *testing.T) {
	lines := func(mid string) *LyricDoc {
		return &LyricDoc{Lines: []LyricLine{
			{At: 28 * 1e9, Text: "故事的小黄花"},
			{At: 32 * 1e9, Text: mid},
			{At: 36 * 1e9, Text: "从出生那年就飘着"},
		}}
	}
	longLine := strings.Repeat("很长的歌词沿着轨道慢慢转", 6)
	longTrans := strings.Repeat("很长的译文也要完整读完", 3)
	cases := []struct {
		name      string
		w, h      int
		doc       *LyricDoc
		wantText  string
		boundText string
	}{
		{"normal", 1100, 720, lines("童年的荡秋千"), "", ""},
		{"empty", 1100, 720, nil, "暂无歌词", ""},
		{"long", 1100, 720, lines(longLine), "", ""},
		{"narrow", 560, 720, lines("窄窗里的歌词也要读得清"), "窄窗里的歌词也要读得清", ""},
		{"narrow-long", 560, 720, lines(longLine), "", longLine},
		{"narrow-translation", 560, 720, &LyricDoc{Lines: []LyricLine{
			{At: 28 * 1e9, Text: "今日の夕陽"},
			{At: 32 * 1e9, Text: "今日所见夕阳", Translation: longTrans},
			{At: 36 * 1e9, Text: "また明日"},
		}}, longTrans, longTrans},
		{"minimum-window", 640, 480, &LyricDoc{Lines: []LyricLine{
			{At: 28 * 1e9, Text: "今日の夕陽"},
			{At: 32 * 1e9, Text: "今日所见夕阳", Translation: "今日的夕阳 漫天散落的星点"},
			{At: 36 * 1e9, Text: "また明日"},
		}}, "今日的夕阳 漫天散落的星点", "今日的夕阳 漫天散落的星点"},
		{"mixed", 1100, 720, lines("We sing 晴天 together 到天亮"), "", ""},
		{"translation", 1100, 720, &LyricDoc{Lines: []LyricLine{
			{At: 28 * 1e9, Text: "今日の夕陽"},
			{At: 32 * 1e9, Text: "今日所见夕阳", Translation: "今日的夕阳 漫天散落的星点"},
			{At: 36 * 1e9, Text: "また明日"},
		}}, "今日的夕阳 漫天散落的星点", ""},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			s, _ := npTestShell(t, ShellDeps{})
			s.lyricsSongID = s.nowPlaying.ID
			s.lyricDoc = tc.doc
			s.npSkin = "claddagh"
			s.npSkinPick = npSkinIndex("claddagh")
			s.npOpen = true
			tt := ui.NewTester(ShellView(s), tc.w, tc.h)
			tt.Frame()
			img := tt.Image()
			if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
				t.Fatalf("%s 帧为空", tc.name)
			}
			if tc.wantText != "" && !tt.HasText(tc.wantText) {
				t.Fatalf("%s 未显示 %q：%q", tc.name, tc.wantText, tt.Texts())
			}
			if tc.boundText != "" {
				r, ok := tt.Find(tc.boundText)
				if !ok {
					t.Fatalf("%s 找不到 %q 的边界：%q", tc.name, tc.boundText, tt.Texts())
				}
				// 底部控件区从窗口底往上 122 DIP；正文/译文不能压进去。
				if maxBottom := float32(tc.h - 122); r.Y+r.H > maxBottom+1 {
					t.Fatalf("%s 文本压到底部控件：bottom=%v > %v", tc.name, r.Y+r.H, maxBottom)
				}
			}
		})
	}
}

// claddaghTickingPlayer 的位置每次调用都前进一格，用来证明回环在
// ReduceMotion/motionOff 下仍请求了重绘帧（没有重绘就不会再调用 Position）。
type claddaghTickingPlayer struct {
	fakePlayer
	base  time.Duration
	step  time.Duration
	calls int
}

func (p *claddaghTickingPlayer) Position() time.Duration {
	p.calls++
	return p.base + time.Duration(p.calls)*p.step
}

// TestCladdaghFrameScheduling：ReduceMotion / motionOff 只关闭缓动，不能
// 让播放中的歌词停止请求重绘（否则进度和高亮冻结）。
func TestCladdaghFrameScheduling(t *testing.T) {
	cases := []struct {
		name   string
		w, h   int
		motion int
	}{
		{"ring-reduce-motion", 1100, 720, 0},
		{"ring-motion-off", 1100, 720, motionOff},
		{"narrow-reduce-motion", 560, 720, 0},
		{"narrow-motion-off", 560, 720, motionOff},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			s, _ := npTestShell(t, ShellDeps{})
			p := &claddaghTickingPlayer{
				fakePlayer: fakePlayer{dur: 180 * time.Second, playing: true},
				base:       32 * time.Second,
				step:       40 * time.Millisecond,
			}
			s.player = p
			s.lyricsSongID = s.nowPlaying.ID
			s.lyricDoc = &LyricDoc{Lines: []LyricLine{
				{At: 28 * 1e9, Text: "故事的小黄花"},
				{At: 32 * 1e9, Text: "从出生那年就飘着"},
				{At: 36 * 1e9, Text: "童年的荡秋千"},
			}}
			s.motionLevel = tc.motion
			s.npSkin = "claddagh"
			s.npSkinPick = npSkinIndex("claddagh")
			s.npOpen = true
			tt := ui.NewTesterWith(ShellView(s), tc.w, tc.h, ui.TesterOptions{
				Preferences: ui.Preferences{ReduceMotion: true},
			})
			tt.Frame()
			beforeCalls := p.calls
			beforeTurn := s.npCladdagh.turn
			tt.Advance(140 * time.Millisecond)
			if p.calls <= beforeCalls {
				t.Fatalf("播放中即使 ReduceMotion/motionOff 也应请求重绘帧（Position 调用 %d 次）", p.calls)
			}
			if tc.w == 1100 && s.npCladdagh.turn == beforeTurn {
				t.Fatalf("环形模式应随播放进度推进环转角: %v", s.npCladdagh.turn)
			}
		})
	}
}

func TestPendoloSkinDegrades(t *testing.T) {
	// 小窗 + 减弱动效：细节降到最小、相位冻结且刷新率降到 4fps，渲染仍不 panic。
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "故事的小黄花", Translation: "The little yellow flowers", Romanization: "Gu Shi De Xiao Huang Hua"},
		{At: 5 * 1e9, Text: "从出生那年就飘着"},
	}}
	s.npSkin = "pendolo"
	s.npSkinPick = npSkinIndex("pendolo")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 640, 420)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if img := tt.Image(); img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatal("时计降级路径帧为空")
	}
}

func TestPhotoWallMenusAndZoom(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.npSkin = "photoWall"
	s.npSkinPick = npSkinIndex("photoWall")
	s.npOpen = true
	// 直接调手势辅助：缩放收敛、漂移标签、卡片标签。
	if got := clampF32(5, 0.6, 1.8); got != 1.8 {
		t.Fatalf("clampF32 上限失败: %v", got)
	}
	if clampF32(-1, 0.6, 1.8) != 0.6 {
		t.Fatalf("clampF32 下限失败")
	}
	if pwDriftLabel(true) != "自动漂移：开" || pwDriftLabel(false) != "自动漂移：关" {
		t.Fatal("漂移标签不符")
	}
	if pwCardLabel(0) != "小" || pwCardLabel(1) != "中" || pwCardLabel(2) != "大" {
		t.Fatal("卡片尺寸标签不符")
	}
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
}
