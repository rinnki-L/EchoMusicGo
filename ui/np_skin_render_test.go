package ui

// 播放页皮肤渲染冒烟：五款皮肤各出一帧，保证经典之外的新皮肤（封面歌词/照片墙/
// KTV/时计）能构建、不 panic（静态回退路径；视频真机由 dev 手验）。

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNowPlayingSkinsRender(t *testing.T) {
	for _, skin := range []string{"classic", "cover", "photoWall", "ktv", "pendolo"} {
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
