package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 镜台渲染冒烟：小窗 + ReduceMotion 走最低画质，仍然出帧、字块布局生成。
func TestDioramaSkinRenderReducedMotion(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "故事的小黄花"},
		{At: 5 * 1e9, Text: "从出生那年就飘着", Translation: "The little yellow flower"},
		{At: 10 * 1e9, Text: "童年的荡秋千"},
	}}
	s.npSkin = "diorama"
	s.npSkinPick = npSkinIndex("diorama")
	s.motionLevel = motionOff
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 640, 480)
	tt.Frame()
	img := tt.Image()
	if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatal("镜台小窗帧为空")
	}
	if s.npDiorama.q.Level != dioQualityMinimal {
		t.Fatalf("小窗+ReduceMotion 应走最低画质，得 %+v", s.npDiorama.q)
	}
	if len(s.npDiorama.planes) == 0 {
		t.Fatal("镜台字块布局为空")
	}
	if len(s.npDiorama.scene.Formations) == 0 || dioScenePointCount(s.npDiorama.scene) == 0 {
		t.Fatal("镜台点云布景为空")
	}
}

// 无歌词时镜台仍应画出空间背景与占位文案，不 panic。
func TestDioramaSkinEmptyLyricsRender(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricDoc = &LyricDoc{}
	s.npSkin = "diorama"
	s.npSkinPick = npSkinIndex("diorama")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 900, 620)
	tt.Frame()
	if img := tt.Image(); img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatal("镜台空歌词帧为空")
	}
}

// 换歌后镜台应重置粒子布景与文本测量缓存，不能沿用上一首的随机种子。
func TestDioramaStateResetsPerSong(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.npSkin = "diorama"
	s.npSkinPick = npSkinIndex("diorama")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	first := s.npDiorama.seed
	q := newLocalQueue(song("9", "另一首"))
	q.SetIndex(0)
	s.queue = q
	s.nowPlaying = song("9", "另一首")
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{{At: 0, Text: "新的歌词"}}}
	s.lyricsSongID = s.nowPlaying.ID
	// 新开一个 Tester 会按新状态重建视图，等价于真实窗口的 invalidate。
	tt2 := ui.NewTester(ShellView(s), 1000, 700)
	tt2.Frame()
	if s.npDiorama.song != s.nowPlaying.ID || s.npDiorama.seed == first {
		t.Fatalf("换歌未重置镜台状态：skin=%q now=%q open=%v song=%q seed=%d first=%d",
			s.npSkin, s.nowPlaying.ID, s.npOpen, s.npDiorama.song, s.npDiorama.seed, first)
	}
	if len(s.npDiorama.planes) == 0 {
		t.Fatal("换歌后字块布局为空")
	}
}

func TestDioramaLineSeekTarget(t *testing.T) {
	lines := dioTestLines("第一句", "第二句")
	planes := dioLayoutText(lines, 1, 0, 900, 600, 1, dioQuality{Level: dioQualityFull},
		dioCamera{FOV: dioDefaultFOV}, dioTestMeasure)
	active, ok := dioFindPlane(planes, 1, dioTextLyric)
	if !ok {
		t.Fatal("未生成当前句字块")
	}
	if got := dioHitLine(planes, active.X, active.Y); got != 1 {
		t.Fatalf("点击当前句应命中第 1 句，得 %d", got)
	}
}

// 点击空间字块应 seek 到该句（Tester 走真实元素命中链路）。
func TestDioramaClickLyricSeeks(t *testing.T) {
	s, p := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "第一句"},
		{At: 5 * 1e9, Text: "第二句"},
		{At: 10 * 1e9, Text: "第三句"},
	}}
	s.npSkin = "diorama"
	s.npSkinPick = npSkinIndex("diorama")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	active, ok := dioFindPlane(s.npDiorama.planes, 2, dioTextLyric)
	if !ok {
		t.Fatalf("未生成当前句字块：%d planes", len(s.npDiorama.planes))
	}
	// 播放页主体从窗口 y=96 开始（顶栏 + 页签）。
	tt.ClickAt(active.X, active.Y+96)
	if p.seeks == 0 {
		t.Fatalf("点击歌词未触发 seek（plane=%+v）", active)
	}
}
