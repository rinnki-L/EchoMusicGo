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
	"math"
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
			AlbumTitle: func() *string { v := "叶惠美"; return &v }(),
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
	out := p.an
	// 让各频段随时间起伏，瀑布截出来才有纹理（真机是解码 PCM 自然变化）。
	now := float64(time.Now().UnixNano()%int64(time.Second)) / float64(time.Second)
	for b := 2; b < 48; b++ {
		k := float32(0.55 + 0.45*math.Sin(now*7+float64(b)*0.55))
		out.L[b] *= k
		out.R[b] *= k
	}
	return out, true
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
func (p *gpuDemoPlayer) AnalysisIntegratedLoudness() (float64, float64, bool) {
	return -13.2, -4.8, true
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
	// 一条有坡度的宽带频谱（更像真实音乐），让瀑布/频谱截图有内容。
	for b := 2; b < 48; b++ {
		amp := 0.95 * math.Exp(-float64(b)/70) * (0.75 + 0.25*math.Abs(math.Sin(float64(b)*1.7)))
		p.an.L[b], p.an.R[b] = float32(amp), float32(amp*0.82)
	}
	p.an.RmsL, p.an.RmsR, p.an.Low, p.an.Peak, p.an.Corr = 0.32, 0.29, 0.6, 0.92, 0.88
	s.player = p
	// 预填 30 秒响度环，截图里曲线与动态读数才有内容（真机是播放中自然填满）。
	for i := range s.an.loud {
		s.an.loud[i] = npLufsShown(-18 + 5*math.Sin(float64(i)*0.21))
	}
	s.an.loudN = npLoudSlots
	s.an.loudI = 0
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
				wait := 700 * time.Millisecond
				if tab == npTabAnalysis {
					wait = 2600 * time.Millisecond // 让瀑布/响度攒出足够的列
				}
				time.Sleep(wait)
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
			w.Update(func() { s.npWall.find.query = "夜" })
			shot("09-wall-search", npTabWall, 0, 0, false, false, false)
			// 搜索后墙对准「夜曲」；清掉搜索，免得影响后续背景截图。
			w.Update(func() { s.npWall.find.query = "" })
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
