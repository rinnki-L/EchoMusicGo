package ui

// 播放页皮肤渲染冒烟：四款皮肤各出一帧，保证经典之外的新皮肤（封面歌词/照片墙/
// KTV）能构建、不 panic（静态回退路径；视频真机由 dev 手验）。

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNowPlayingSkinsRender(t *testing.T) {
	for _, skin := range []string{"classic", "cover", "photoWall", "ktv", "claddagh"} {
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

// TestCladdaghRenderStates 覆盖回环皮肤的六种状态：正常、空歌词、长歌词、
// 窄窗口、中英混排与翻译行。只钉「能构建、不 panic、该出现的元素出现」，
// 环形字素的几何由 np_claddagh_test.go 的纯函数单测负责。
func TestCladdaghRenderStates(t *testing.T) {
	lines := func(mid string) *LyricDoc {
		return &LyricDoc{Lines: []LyricLine{
			{At: 28 * 1e9, Text: "故事的小黄花"},
			{At: 32 * 1e9, Text: mid},
			{At: 36 * 1e9, Text: "从出生那年就飘着"},
		}}
	}
	cases := []struct {
		name     string
		w, h     int
		doc      *LyricDoc
		wantText string
	}{
		{"normal", 1100, 720, lines("童年的荡秋千"), ""},
		{"empty", 1100, 720, nil, "暂无歌词"},
		{"long", 1100, 720, lines(strings.Repeat("很长的歌词沿着轨道慢慢转", 6)), ""},
		{"narrow", 560, 720, lines("窄窗里的歌词也要读得清"), "窄窗里的歌词也要读得清"},
		{"mixed", 1100, 720, lines("We sing 晴天 together 到天亮"), ""},
		{"translation", 1100, 720, &LyricDoc{Lines: []LyricLine{
			{At: 28 * 1e9, Text: "今日の夕陽"},
			{At: 32 * 1e9, Text: "今日所见夕阳", Translation: "今日的夕阳 漫天散落的星点"},
			{At: 36 * 1e9, Text: "また明日"},
		}}, "今日的夕阳 漫天散落的星点"},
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
		})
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
