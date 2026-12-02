package ui

// Now Playing 逐页签 / 抽屉 / 风格 / 背景 / 分析播放暂停的帧导出（设置
// ECHO_FRAMES 时写 PNG，供人工比对）。2200×1440@2x = 1100×720 DIP @ scale2。
//
// 注意：Tester 是软件渲染，p.Accelerated()==false，八景 shader 不在帧里绘制，
// 这里用的是封面色渐层替身；八景本身的正确性由 TestBackdropScenesCompile
// （逐一编译）与真窗 GPU 截图（需登录态，属人工项）保证。

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func npFrameShell(t *testing.T) *Shell {
	t.Helper()
	s, p := npTestShell(t, ShellDeps{})
	p.anOK = true
	p.an.L[8], p.an.L[16], p.an.L[30] = 0.7, 0.5, 0.4
	p.an.R[8], p.an.R[16], p.an.R[30] = 0.6, 0.55, 0.35
	p.an.RmsL, p.an.RmsR, p.an.Low, p.an.Corr = 0.3, 0.28, 0.5, 0.9
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "故事的小黄花"},
		{At: 5 * 1e9, Text: "从出生那年就飘着"},
		{At: 10 * 1e9, Text: "童年的荡秋千"},
		{At: 15 * 1e9, Text: "随记忆一直晃到现在"},
	}}
	s.npOpen = true
	return s
}

func TestNowPlayingFrames(t *testing.T) {
	dir := os.Getenv("ECHO_FRAMES")
	if dir == "" {
		t.Skip("ECHO_FRAMES 未设置，跳过截图")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("建截图目录失败：%v", err)
	}
	shot := func(name string, s *Shell) {
		tt := ui.NewTester(ShellView(s), 1100, 720)
		tt.SetScale(2)
		tt.Frame()
		img := tt.Image()
		if img.Bounds().Dx() <= 0 {
			t.Fatalf("%s 帧为空", name)
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("np-%s.png", name)))
		if err != nil {
			t.Fatalf("建图失败：%v", err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("写图失败：%v", err)
		}
	}
	// 五页签（律动单独在三风格里出帧）。
	for _, pg := range []struct {
		tab  int
		name string
	}{{npTabLyrics, "lyrics"}, {npTabAnalysis, "analysis-play"}, {npTabQueue, "queue"}, {npTabWall, "wall"}} {
		s := npFrameShell(t)
		s.npTab = pg.tab
		s.npPillW = 0
		shot(pg.name, s)
	}
	// 律动三风格 + 火花。
	for _, st := range []struct {
		name   string
		style  int
		sparks bool
	}{{"stage-liuguang", 0, false}, {"stage-yunjie", 1, false}, {"stage-qingsu-sparks", 2, true}} {
		s := npFrameShell(t)
		s.npTab = npTabStage
		s.npStageStyle = st.style
		s.npSparks = st.sparks
		shot(st.name, s)
	}
	// 分析暂停。
	{
		s := npFrameShell(t)
		s.npTab = npTabAnalysis
		if p, ok := s.player.(*fakeAnalysisPlayer); ok {
			p.playing = false
		}
		// 先跑一帧填充再暂停定格。
		shot("analysis-pause", s)
	}
	// 评论抽屉。
	{
		s := npFrameShell(t)
		s.loggedIn = true
		s.npComments = true
		s.comments = []CommentRow{{ID: "c1", UserName: "小明", Content: "这首歌陪我很久了", CreatedAt: "刚刚"}}
		s.commentsResourceID = "res1"
		s.commentTotal = 1
		s.commentState = stateLoaded
		shot("comments", s)
	}
	// 九种背景（八景 + 封面色静态）。
	labels := npSceneAllLabels()
	for i := range labels {
		s := npFrameShell(t)
		s.npBackground = i
		shot(fmt.Sprintf("bg-%d-%s", i, string([]rune(npSceneAllLabels()[i])[0:1])), s)
	}
	// 分析播放（带真实频谱数据的替身）。
	{
		s := npFrameShell(t)
		s.npTab = npTabAnalysis
		shot("analysis-play-2", s)
	}
}
