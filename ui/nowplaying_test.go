package ui

// Now Playing 的 Tester / 表驱动测试：五页签、律动菜单、评论抽屉、封面墙、
// 红心、背景切换、分析暂停定格。

import (
	"context"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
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
	an      player.Analysis
	anOK    bool
	rate    int
	bits    int
	chroma  [12]float32
	chromaS float64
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
	return p.chroma, p.chromaS
}
func (p *fakeAnalysisPlayer) AnalysisIntegratedLoudness() (float64, float64, bool) {
	return -13.5, -4.5, true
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
	p := &fakeAnalysisPlayer{fakePlayer: fakePlayer{dur: 180 * time.Second, pos: 32 * time.Second, playing: true}, rate: 44100, bits: 16}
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
		Comments: func(ctx context.Context, resource, id, hash string, page, pageSize uint32) ([]CommentRow, string, uint64, error) {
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

func TestNowPlayingWallSearchDims(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	if err := tt.Click("选歌"); err != nil {
		t.Fatalf("进入选歌失败：%v", err)
	}
	tt.Frame()
	if !tt.HasText("晴天") || !tt.HasText("下雨") {
		t.Fatalf("封面墙未显示队列歌曲：%q", tt.Texts())
	}
	s.npWall.find.query = "晴"
	tt.Frame()
	f := &s.npWall.find
	if !f.finding() || len(f.found) != 1 || f.current() != 0 {
		t.Fatalf("搜索应匹配第 0 首：finding=%v found=%v at=%d", f.finding(), f.found, f.at)
	}
	// 参考是「匹配发亮、其余变暗」，不把不匹配的封面从墙里删掉。
	if !tt.HasText("晴天") || !tt.HasText("下雨") {
		t.Fatalf("搜索时封面仍在，只按匹配变暗：%q", tt.Texts())
	}
}

// TestWallLayout 验封面墙按 2.5 倍纵横比铺列，短队列居中。
func TestWallLayout(t *testing.T) {
	l := layWall(20, 1100, 500, 72, 112)
	if l.cols != 8 || l.rows != 3 {
		t.Fatalf("20 首应排 8×3，得 %d×%d", l.cols, l.rows)
	}
	mid := l.centre(0, 1100, 500, 72, 112)
	if p := l.clamp(ui.Point{X: -99999, Y: 99999}); p.Y != l.bounds.Y+l.bounds.H {
		t.Fatalf("越界应夹到边界：%+v bounds=%+v", p, l.bounds)
	}
	_ = mid
	one := layWall(1, 1100, 500, 72, 112)
	if one.cols != 1 || one.rows != 1 || one.bounds.W != 0 || one.bounds.H != 0 {
		t.Fatalf("单曲应居中且无可拖范围：%+v", one)
	}
}

// TestWallClickPlays 验点墙上的封面切歌，当前曲点击不切。
func TestWallClickPlays(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	if err := tt.Click("选歌"); err != nil {
		t.Fatalf("进入选歌失败：%v", err)
	}
	tt.Frame()
	b, ok := tt.Find("下雨")
	if !ok {
		t.Fatalf("找不到第二首封面：%q", tt.Texts())
	}
	tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	if s.nowPlaying.ID != "2" {
		t.Fatalf("点封面应切到第 2 首，nowPlaying=%s", s.nowPlaying.ID)
	}
}

// TestWallSearchStep 验匹配项之间的前后切换。
func TestWallSearchStep(t *testing.T) {
	s := newTestShell(ShellDeps{})
	q := newLocalQueue(song("1", "晴天"), song("2", "雨爱"), song("3", "雨天"))
	s.queue = q
	s.nowPlaying = song("1", "晴天")
	s.hasPlaying = true
	s.npOpen = true
	s.npTab = npTabWall
	s.motionLevel = motionOff
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	s.npWall.find.query = "雨"
	tt.Frame()
	if got := len(s.npWall.find.found); got != 2 {
		t.Fatalf("应匹配 2 首，得 %d", got)
	}
	if err := tt.Click("下一首匹配"); err != nil {
		t.Fatalf("点下一首匹配失败：%v", err)
	}
	tt.Frame()
	if s.npWall.find.current() != 2 {
		t.Fatalf("应在第 2 个匹配（队列下标 2），得 %d", s.npWall.find.current())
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
	if err := tt.Click("收藏"); err != nil {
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

// TestAnalysisPanePortLayout 验分析页按参考构图渲染关键文案，且缩放后控件仍可点。
func TestAnalysisPanePortLayout(t *testing.T) {
	s, p := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	if err := tt.Click("分析"); err != nil {
		t.Fatalf("进入分析页失败：%v", err)
	}
	tt.Frame()
	for _, want := range []string{"正在播放", "晴天"} {
		if !tt.HasText(want) {
			t.Fatalf("分析页缺 %q：%q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("上一首"); !ok {
		t.Fatal("分析页缺上一首按钮")
	}
	if _, ok := tt.Find("下一首"); !ok {
		t.Fatal("分析页缺下一首按钮")
	}
	if _, ok := tt.Find("暂停"); !ok {
		t.Fatal("播放中应显示暂停按钮")
	}
	if err := tt.Click("暂停"); err != nil {
		t.Fatalf("点暂停失败：%v", err)
	}
	tt.Frame()
	if p.playing {
		t.Fatal("点暂停后仍在播放")
	}
}

// TestAnalysisScaleDropsLyricsWhenShort 验紧凑窗口退到不含歌词的构图。
func TestAnalysisScaleDropsLyricsWhenShort(t *testing.T) {
	s, tall := analysisScale(1100, 624, 10)
	if tall != anTightH {
		t.Fatalf("1100×624 应用紧凑构图，得 tall=%.0f", tall)
	}
	if s < 0.4 || s > 1.1 {
		t.Fatalf("缩放 %.2f 越界", s)
	}
	if _, tall := analysisScale(1100, 1100, 10); tall != anH {
		t.Fatalf("高窗口应保留歌词构图，得 tall=%.0f", tall)
	}
}

// TestAnalysisReadingsFill 验十二项读数、整段响度与动态范围被填上。
func TestAnalysisReadingsFill(t *testing.T) {
	s, p := npTestShell(t, ShellDeps{})
	p.anOK = true
	p.an.L[10] = 0.8
	p.an.L[20] = 0.6
	p.an.RmsL, p.an.RmsR, p.an.Low = 0.3, 0.3, 0.5
	p.chroma = [12]float32{1, 0, 1, 0, 1, 1, 0, 1, 0, 1, 0, 1}
	p.chromaS = 12
	base := time.Unix(2000, 0)
	for i := 0; i < 70; i++ {
		if i%2 == 0 {
			p.an.RmsL, p.an.RmsR = 0.05, 0.05
		} else {
			p.an.RmsL, p.an.RmsR = 0.5, 0.5
		}
		s.an.step(base.Add(time.Duration(i)*100*time.Millisecond), p, "song-1")
	}
	if !s.an.songOK || s.an.songLUFS != -13.5 {
		t.Fatalf("整段响度未读到：ok=%v lufs=%.1f", s.an.songOK, s.an.songLUFS)
	}
	if s.an.dr <= 0 {
		t.Fatal("动态范围应大于 0")
	}
	if s.an.key == "" {
		t.Fatal("调性未测出")
	}
	got := s.anReadings()
	if got[0] == "--" || got[2] == "--" || got[8] == "--" {
		t.Fatalf("读数未填：%v", got)
	}
	if got[11] != "-02:28" {
		t.Fatalf("剩余时间 %q，期望 -02:28", got[11])
	}
}

// TestDynamicRange 验动态范围算法：静音/过短为 0，响轻交替为正。
func TestDynamicRange(t *testing.T) {
	ring := make([]float32, npLoudSlots)
	for i := 0; i < 100; i++ {
		if i%2 == 0 {
			ring[i] = 0.05
		} else {
			ring[i] = 0.5
		}
	}
	if dr := dynamicRange(ring, 100, 100); dr <= 0 {
		t.Fatalf("响轻交替应有动态范围，得 %.1f", dr)
	}
	if dr := dynamicRange(ring, 0, 10); dr != 0 {
		t.Fatalf("样本不足应返回 0，得 %.1f", dr)
	}
}

// TestAnalysisGramAccumulates 验分析页连续出帧时瀑布真的在推列。
func TestAnalysisGramAccumulates(t *testing.T) {
	s := npFrameShell(t)
	s.npTab = npTabAnalysis
	if p, ok := s.player.(*fakeAnalysisPlayer); ok {
		for b := 2; b < 48; b++ {
			amp := 0.8 * math.Exp(-float64(b)/24) * (0.62 + 0.38*math.Abs(math.Sin(float64(b)*1.7)))
			p.an.L[b], p.an.R[b] = float32(amp), float32(amp*0.82)
		}
	}
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if s.an.gramCols < 50 {
		t.Fatalf("3 秒内瀑布只推了 %d 列，期望 > 50", s.an.gramCols)
	}
	if s.an.loudN < 25 {
		t.Fatalf("3 秒内响度环只攒了 %d 点", s.an.loudN)
	}
	if dir := os.Getenv("ECHO_ANALYSIS_PNG"); dir != "" {
		os.MkdirAll(dir, 0755)
		f, err := os.Create(filepath.Join(dir, "analysis-software.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

// TestAnalysisLyricsByHeight 验构图够高时显示当前歌词，矮窗省略（不重叠）。
func TestAnalysisLyricsByHeight(t *testing.T) {
	s := npFrameShell(t)
	s.npTab = npTabAnalysis
	tall := ui.NewTester(ShellView(s), 1100, 1000)
	tall.Frame()
	if !tall.HasText("随记忆一直晃到现在") {
		t.Fatalf("高窗分析页应显示当前歌词：%q", tall.Texts())
	}
	short := npFrameShell(t)
	short.npTab = npTabAnalysis
	st := ui.NewTester(ShellView(short), 1100, 720)
	st.Frame()
	if st.HasText("随记忆一直晃到现在") {
		t.Fatal("矮窗应省略卡下歌词")
	}
}

// TestWallDragMoves 验封面墙可任意方向拖动，且松手停在边界内。
func TestWallDragMoves(t *testing.T) {
	s := newTestShell(ShellDeps{})
	var songs []domain.SearchSong
	for i := 0; i < 64; i++ {
		songs = append(songs, song(fmt.Sprintf("%d", i+1), fmt.Sprintf("歌%d", i+1)))
	}
	s.queue = newLocalQueue(songs...)
	s.queue.SetIndex(0)
	s.nowPlaying = songs[0]
	s.hasPlaying = true
	s.npOpen = true
	s.npTab = npTabWall
	s.motionLevel = motionOff
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	before := s.npWall.off
	tt.Press(700, 500)
	for k := 1; k <= 6; k++ {
		tt.Move(700-float32(k)*20, 500-float32(k)*12)
	}
	tt.Release(580, 428)
	tt.Frame()
	if s.npWall.off == before {
		t.Fatalf("拖动应改变墙的偏移，仍为 %+v", s.npWall.off)
	}
	l := layWall(len(songs), 1100, 720-96, 72, 112)
	got := s.npWall.off
	if got.X < l.bounds.X-0.5 || got.X > l.bounds.X+l.bounds.W+0.5 ||
		got.Y < l.bounds.Y-0.5 || got.Y > l.bounds.Y+l.bounds.H+0.5 {
		t.Fatalf("拖动后越界：off=%+v bounds=%+v", got, l.bounds)
	}
}

// TestWallSongShowsLyrics 验墙上方正在播放卡显示当前与下一句歌词。
func TestWallSongShowsLyrics(t *testing.T) {
	s := npFrameShell(t)
	s.npTab = npTabWall
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("随记忆一直晃到现在") {
		t.Fatalf("选歌页应显示当前歌词：%q", tt.Texts())
	}
	if !tt.HasText("晴天") || !tt.HasText("歌手") {
		t.Fatalf("选歌页应显示歌名/歌手：%q", tt.Texts())
	}
}

// TestWallSearchTyping 验页签右侧搜索框可聚焦输入并把匹配结果算出来。
func TestWallSearchTyping(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := openNP(t, s)
	if err := tt.Click("选歌"); err != nil {
		t.Fatalf("进入选歌失败：%v", err)
	}
	tt.Frame()
	if err := tt.Click("搜索这里的歌"); err != nil {
		t.Fatalf("点搜索框失败：%v", err)
	}
	tt.Type("下")
	tt.Frame()
	if s.npWall.find.query != "下" {
		t.Fatalf("搜索词未落到状态：%q", s.npWall.find.query)
	}
	if f := &s.npWall.find; len(f.found) != 1 || f.current() != 1 {
		t.Fatalf("「下」应匹配第 2 首，found=%v at=%d", f.found, f.at)
	}
}
