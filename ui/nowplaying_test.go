package ui

// Now Playing 的 Tester / 表驱动测试：五页签、律动菜单、评论抽屉、封面墙、
// 红心、背景切换、分析暂停定格。

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/player"
)

// fakeAnalysisPlayer 满足 PlayerControl + npAnalyzer。
type fakeAnalysisPlayer struct {
	fakePlayer
	an   player.Analysis
	anOK bool
	rate int
	bits int
}

func (p *fakeAnalysisPlayer) Analysis() (player.Analysis, bool) { return p.an, p.anOK }
func (p *fakeAnalysisPlayer) AnalysisLows(dst []float32) (int, float64) {
	for i := range dst {
		dst[i] = 0
	}
	return 0, 0
}
func (p *fakeAnalysisPlayer) AnalysisBandHz(b int) float32 { return 440 }
func (p *fakeAnalysisPlayer) AnalysisLoudness() (float64, float64, bool) {
	return -14, -14, true
}
func (p *fakeAnalysisPlayer) AnalysisPeak(seconds float64) float32 { return 0.5 }
func (p *fakeAnalysisPlayer) AnalysisChroma() ([12]float32, float64) {
	return [12]float32{}, 0
}
func (p *fakeAnalysisPlayer) SourceFormat() (int, int) { return p.rate, p.bits }

func npTestShell(t *testing.T, deps ShellDeps) (*Shell, *fakeAnalysisPlayer) {
	t.Helper()
	s := newTestShell(deps)
	q := newLocalQueue(song("1", "晴天"), song("2", "下雨"))
	q.SetIndex(0)
	s.queue = q
	s.nowPlaying = song("1", "晴天")
	s.hasPlaying = true
	p := &fakeAnalysisPlayer{fakePlayer: fakePlayer{dur: 180 * time.Second, pos: 30 * time.Second, playing: true}, rate: 44100, bits: 16}
	s.player = p
	return s, p
}

func openNP(t *testing.T, s *Shell) *ui.Tester {
	t.Helper()
	s.toggleNowPlaying()
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	return tt
}

func TestNowPlayingFiveTabs(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	for _, label := range npTabs {
		if !tt.HasText(label) {
			t.Fatalf("页签 %q 未显示：%q", label, tt.Texts())
		}
	}
	for i, label := range []string{"律动", "分析", "待播清单", "选歌", "歌词"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("点击页签 %q 失败：%v", label, err)
		}
		tt.Frame()
		want := map[string]int{"律动": npTabStage, "分析": npTabAnalysis, "待播清单": npTabQueue, "选歌": npTabWall, "歌词": npTabLyrics}[label]
		if s.npTab != want {
			t.Fatalf("点 %q 后 npTab=%d，期望 %d（第 %d 次）", label, s.npTab, want, i)
		}
	}
}

func TestNowPlayingSceneSwitch(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	if s.npBackground != 0 {
		t.Fatalf("默认背景 = %d，期望 0", s.npBackground)
	}
	if err := tt.Click("背景 · 烟雾"); err != nil {
		t.Fatalf("打开背景菜单失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("丝绸") {
		t.Fatal("背景菜单未列出丝绸")
	}
	if err := tt.Click("丝绸"); err != nil {
		t.Fatalf("选择丝绸失败：%v", err)
	}
	tt.Frame()
	if s.npBackground != 1 {
		t.Fatalf("切换后背景 = %d，期望 1", s.npBackground)
	}
}

func TestNowPlayingRhythmMenu(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	if err := tt.Click("律动"); err != nil {
		t.Fatalf("进入律动页失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("律动效果：流光") {
		t.Fatalf("律动页右侧未出现律动效果菜单：%q", tt.Texts())
	}
	if err := tt.Click("律动效果：流光"); err != nil {
		t.Fatalf("打开律动效果菜单失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("云阶") || !tt.HasText("倾诉") || !tt.HasText("开启火花") {
		t.Fatalf("律动效果菜单项缺失：%q", tt.Texts())
	}
	if err := tt.Click("云阶"); err != nil {
		t.Fatalf("选择云阶失败：%v", err)
	}
	tt.Frame()
	if s.npStageStyle != 1 {
		t.Fatalf("风格 = %d，期望 1（云阶）", s.npStageStyle)
	}
	if err := tt.Click("律动效果：云阶"); err != nil {
		t.Fatalf("再次打开律动效果菜单失败：%v", err)
	}
	tt.Frame()
	if err := tt.Click("开启火花"); err != nil {
		t.Fatalf("开启火花失败：%v", err)
	}
	tt.Frame()
	if !s.npSparks {
		t.Fatal("火花未开启")
	}
}

func TestNowPlayingCommentDrawer(t *testing.T) {
	updates := make(chan func(), 8)
	deps := ShellDeps{
		Update: func(fn func()) { updates <- fn },
		Comments: func(ctx context.Context, resource, id string, page, pageSize uint32) ([]CommentRow, string, uint64, error) {
			return []CommentRow{{ID: "c1", UserID: "u1", UserName: "小明", Content: "好听的歌", Mine: false}}, "res1", 1, nil
		},
	}
	s, _ := npTestShell(t, deps)
	s.loggedIn = true
	tt := openNP(t, s)
	if err := tt.Click("评论"); err != nil {
		t.Fatalf("点击评论按钮失败：%v", err)
	}
	// 在主线程泵入异步更新，避免与帧构建并发。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(s.comments) == 0 {
		select {
		case fn := <-updates:
			fn()
		default:
			time.Sleep(2 * time.Millisecond)
		}
		tt.Frame()
	}
	if !s.npComments {
		t.Fatal("评论抽屉未打开")
	}
	if len(s.comments) == 0 || s.comments[0].Content != "好听的歌" {
		t.Fatalf("评论未加载：%+v", s.comments)
	}
	tt.Frame()
	if !tt.HasText("好听的歌") {
		t.Fatalf("评论未显示在抽屉：%q", tt.Texts())
	}
}

func TestNowPlayingWallFilter(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	if err := tt.Click("选歌"); err != nil {
		t.Fatalf("进入选歌失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("晴天") || !tt.HasText("下雨") {
		t.Fatalf("封面墙未显示队列歌曲：%q", tt.Texts())
	}
	s.npWall.query = "晴"
	tt.Frame()
	if !tt.HasText("晴天") {
		t.Fatal("过滤后应显示晴天")
	}
	if tt.HasText("下雨") {
		t.Fatal("过滤后不应显示下雨")
	}
}

func TestNowPlayingHeartToggle(t *testing.T) {
	var called int32
	updates := make(chan func(), 8)
	deps := ShellDeps{
		Update: func(fn func()) { updates <- fn },
		ToggleFavorite: func(ctx context.Context, song domain.SearchSong) (bool, error) {
			atomic.StoreInt32(&called, 1)
			return true, nil
		},
	}
	s, _ := npTestShell(t, deps)
	s.loggedIn = true
	tt := openNP(t, s)
	if err := tt.Click("♡ 收藏"); err != nil {
		t.Fatalf("点击红心失败：%v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !s.npLiked {
		select {
		case fn := <-updates:
			fn()
		default:
			time.Sleep(2 * time.Millisecond)
		}
		tt.Frame()
	}
	if atomic.LoadInt32(&called) == 0 {
		t.Fatal("红心未调用 ToggleFavorite")
	}
	if !s.npLiked {
		t.Fatalf("红心应变为已收藏（npLiked）")
	}
}

func TestAnalysisPauseFreezes(t *testing.T) {
	var v npAnalysisView
	p := &fakeAnalysisPlayer{fakePlayer: fakePlayer{playing: true}, anOK: true, rate: 44100, bits: 16}
	p.an.L[10] = 0.8
	p.an.L[20] = 0.6
	p.an.RmsL, p.an.RmsR, p.an.Low = 0.3, 0.3, 0.5
	t0 := time.Unix(1000, 0)
	v.step(t0, p, "song-1")
	gotL := v.l
	gotLV := v.lvL
	if gotL[10] == 0 {
		t.Fatal("播放时分析应被填充")
	}
	// 暂停：不再喂数据。
	p.playing = false
	v.step(t0.Add(200*time.Millisecond), p, "song-1")
	if v.l != gotL || v.lvL != gotLV {
		t.Fatal("暂停后分析应定格不变")
	}
	if v.paused <= 0 {
		t.Fatal("暂停遮罩应渐显")
	}
}

func TestAnalysisOnlyMeasuredOnPane(t *testing.T) {
	defer player.SetAnalyzing(false)
	s, _ := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	// 默认歌词页：不测量。
	if player.Analyzing() {
		t.Fatal("歌词页不应开启分析")
	}
	if err := tt.Click("分析"); err != nil {
		t.Fatalf("进入分析页失败：%v", err)
	}
	tt.Frame()
	if !player.Analyzing() {
		t.Fatal("分析页应开启分析测量")
	}
	if err := tt.Click("歌词"); err != nil {
		t.Fatalf("回到歌词页失败：%v", err)
	}
	tt.Frame()
	if player.Analyzing() {
		t.Fatal("离开分析页后应关闭分析")
	}
}

func TestNowPlayingOpensOnlyWithTrack(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.toggleNowPlaying()
	if s.npOpen {
		t.Fatal("没有播放曲目时不应打开播放页")
	}
	if s.notice == "" {
		t.Fatal("应提示先播放")
	}
}
