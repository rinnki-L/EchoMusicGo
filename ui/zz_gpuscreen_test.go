//go:build gpuscreen

package ui

// 真窗 GPU 截图（仅 -tags gpuscreen 手工运行，不进 CI/常规测试）。
//
// 目的：在真实窗口（KDE Wayland，2x DPI）里把 Now Playing 逐页签 / 评论抽屉 /
// 律动三风格+火花 / 九种背景（八景 shader + 封面色静态）/ 分析播放暂停渲染成
// 2200×1440 PNG，用真 GPU 呈现 ui/shader 八景（Tester 软件渲染会退回渐层，看不到
// 八景像素）。输出目录由 ECHO_GPU_FRAMES 指定。
//
// 用法：
//   ECHO_GPU_FRAMES=/tmp/opencode/np-gpu \
//     go test -tags gpuscreen ./ui -run TestGPUFrames -count=1
//
// TestMain 在 main goroutine 上跑 mygo.App.Run，打开一个 1100×720 DIP（2x → 2200×1440）
// 的真窗，逐状态 w.Update 改状态、等一帧、w.CapturePage 存盘。

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/player"
)

func gpuDemoSongs() []domain.SearchSong {
	names := []string{"晴天", "七里香", "夜曲", "稻香", "告白气球", "半岛铁盒",
		"简单爱", "以父之名", "菊花台", "青花瓷", "东风破", "发如雪"}
	out := make([]domain.SearchSong, 0, len(names))
	for i, n := range names {
		out = append(out, domain.SearchSong{SongSummary: domain.SongSummary{
			ID: fmt.Sprintf("%d", 1000+i), Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f90",
			Title: n, AlbumID: "222",
			Artists:    []domain.ArtistRef{{Name: "周杰伦"}},
			DurationMS: func() *uint64 { v := uint64(225000); return &v }(),
		}})
	}
	return out
}

// gpuDemoPlayer 是 PlayerControl + 分析读法的演示实现。
type gpuDemoPlayer struct {
	playing bool
	pos     time.Duration
	dur     time.Duration
	an      player.Analysis
}

func (p *gpuDemoPlayer) Play()                   { p.playing = true }
func (p *gpuDemoPlayer) Pause()                  { p.playing = false }
func (p *gpuDemoPlayer) Stop()                   { p.playing = false }
func (p *gpuDemoPlayer) Playing() bool           { return p.playing }
func (p *gpuDemoPlayer) SetVolume(v float64)     {}
func (p *gpuDemoPlayer) Position() time.Duration { return p.pos }
func (p *gpuDemoPlayer) Duration() time.Duration { return p.dur }
func (p *gpuDemoPlayer) Seek(t time.Duration)    { p.pos = t }
func (p *gpuDemoPlayer) Analysis() (player.Analysis, bool) {
	return p.an, true
}
func (p *gpuDemoPlayer) AnalysisLows(dst []float32) (int, float64) {
	// 造一段稳定的 120 BPM 低频，让 BPM 有值。
	for i := range dst {
		if i%23 == 0 {
			dst[i] = 0.9
		} else {
			dst[i] = 0.15
		}
	}
	return len(dst), 48000.0 / 1024
}
func (p *gpuDemoPlayer) AnalysisBandHz(b int) float32 { return 440 }
func (p *gpuDemoPlayer) AnalysisLoudness() (float64, float64, bool) {
	return -12.5, -14.2, true
}
func (p *gpuDemoPlayer) AnalysisPeak(seconds float64) float32 { return 0.92 }
func (p *gpuDemoPlayer) AnalysisChroma() ([12]float32, float64) {
	var ch [12]float32
	for _, i := range []int{0, 2, 4, 5, 7, 9, 11} {
		ch[i] = 1
	}
	return ch, 12
}
func (p *gpuDemoPlayer) SourceFormat() (int, int) { return 44100, 16 }

func gpuDemoShell() *Shell {
	s := NewShell(ShellDeps{Update: func(fn func()) { fn() }})
	songs := gpuDemoSongs()
	q := newLocalQueue(songs...)
	q.SetIndex(0)
	s.queue = q
	s.nowPlaying = songs[0]
	s.hasPlaying = true
	s.loggedIn = true
	p := &gpuDemoPlayer{playing: true, pos: 32 * time.Second, dur: 225 * time.Second}
	p.an.L[6], p.an.L[12], p.an.L[20], p.an.L[30], p.an.L[44] = 0.85, 0.7, 0.55, 0.4, 0.25
	p.an.R[6], p.an.R[12], p.an.R[20], p.an.R[30], p.an.R[44] = 0.75, 0.65, 0.6, 0.35, 0.2
	p.an.RmsL, p.an.RmsR, p.an.Low, p.an.Peak, p.an.Corr = 0.32, 0.29, 0.6, 0.92, 0.88
	s.player = p
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "故事的小黄花"},
		{At: 5 * 1e9, Text: "从出生那年就飘着"},
		{At: 10 * 1e9, Text: "童年的荡秋千"},
		{At: 15 * 1e9, Text: "随记忆一直晃到现在"},
		{At: 20 * 1e9, Text: "Re So So Si Do Si La"},
		{At: 25 * 1e9, Text: "吹着前奏望着天空"},
		{At: 30 * 1e9, Text: "我想起花瓣试着掉落"},
	}}
	s.npFavCount, s.npCommentCnt, s.npLiked, s.npFavKnown = 12345, 678, true, true
	s.npOpen = true
	s.npSceneLoad = true
	s.npPillW = 0
	return s
}

func gpuApply(s *Shell, tab, style, scene int, sparks, paused, comments bool) {
	s.npTab = tab
	s.npStageStyle = style
	s.npBackground = scene
	s.npSparks = sparks
	s.npComments = comments
	s.npCalm = false
	s.npPillW = 0
	if p, ok := s.player.(*gpuDemoPlayer); ok {
		p.playing = !paused
	}
	if comments {
		s.comments = []CommentRow{
			{ID: "c1", UserName: "小明", Content: "这首歌陪我很久了，前奏一响就回到那年夏天。", CreatedAt: "2 分钟前"},
			{ID: "c2", UserName: "阿花", Content: "Re So So Si Do Si La", CreatedAt: "昨天"},
		}
		s.commentsResourceID = "res1"
		s.commentState = stateLoaded
		s.commentTotal = 678
	}
}

func TestGPUFrames(t *testing.T) {
	// 全部截图在 TestMain 里做；这里只作 -run 的锚点。
}

func TestMain(m *testing.M) {
	dir := os.Getenv("ECHO_GPU_FRAMES")
	if dir == "" {
		os.Exit(m.Run())
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Println("mkdir:", err)
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		s := gpuDemoShell()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:          "Now Playing",
			Width:          1100,
			Height:         720,
			UseContentSize: true,
			Frameless:      true,
			Content:        ui.View(ShellView(s)),
		})
		w.SetContentSize(1100, 720)
		go func() {
			time.Sleep(1400 * time.Millisecond)
			shot := func(name string, tab, style, scene int, sparks, paused, comments bool) {
				path := filepath.Join(dir, "np-"+name+".png")
				if _, err := os.Stat(path); err == nil {
					return // 已截过，续跑时跳过
				}
				w.Update(func() { gpuApply(s, tab, style, scene, sparks, paused, comments) })
				time.Sleep(700 * time.Millisecond)
				png, err := w.CapturePage()
				if err != nil {
					fmt.Println("capture", name, err)
					return
				}
				if err := os.WriteFile(path, png, 0644); err != nil {
					fmt.Println("write", name, err)
					return
				}
				fmt.Println("wrote", path, len(png))
			}
			shot("01-lyrics", npTabLyrics, 0, 0, false, false, false)
			shot("02-stage-liuguang", npTabStage, 0, 0, false, false, false)
			shot("03-stage-yunjie", npTabStage, 1, 0, false, false, false)
			shot("04-stage-qingsu-sparks", npTabStage, 2, 0, true, false, false)
			shot("05-analysis-play", npTabAnalysis, 0, 0, false, false, false)
			shot("06-analysis-pause", npTabAnalysis, 0, 0, false, true, false)
			shot("07-queue", npTabQueue, 0, 0, false, false, false)
			shot("08-wall", npTabWall, 0, 0, false, false, false)
			shot("09-comments", npTabLyrics, 0, 0, false, false, true)
			for i := 0; i <= len(npSceneLabels); i++ {
				shot(fmt.Sprintf("bg-%d", i), npTabLyrics, 0, i, false, false, false)
			}
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
	os.Exit(0)
}
