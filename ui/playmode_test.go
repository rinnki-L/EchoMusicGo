package ui

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/services"
)

// ui 的本地队列与 services.Queue 必须是同一套模式语义。
var _ Queue = (*services.Queue)(nil)

func TestNextPlayModeCycles(t *testing.T) {
	want := []string{PlayModeLoop, PlayModeSingle, PlayModeShuffle, PlayModeSequence}
	mode := PlayModeSequence
	for i, w := range want {
		mode = NextPlayMode(mode)
		if mode != w {
			t.Fatalf("第 %d 次切换 = %q, want %q", i+1, mode, w)
		}
	}
	// 未知值从顺序播放开始。
	if got := NextPlayMode("bogus"); got != PlayModeLoop {
		t.Fatalf("未知值应视作顺序播放再切一次: %q", got)
	}
}

func TestPlayModeLabelsCoverAllModes(t *testing.T) {
	for _, mode := range playModeOrder {
		if label := playModeLabel(mode); label == "" {
			t.Fatalf("模式 %q 缺标签", mode)
		}
	}
	if playModeLabel("bogus") != playModeLabels[PlayModeSequence] {
		t.Fatal("未知模式应显示顺序播放")
	}
}

// 播放栏按钮点一下切一个模式，四次回到原点；模式写到队列上并落盘。
func TestPlayerBarModeButtonCycles(t *testing.T) {
	var saved []string
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	s := newTestShell(ShellDeps{
		Queue:        q,
		SavePlayMode: func(mode string) error { saved = append(saved, mode); return nil },
	})
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	// 阶段二起模式按钮是图标按钮：模式名在 Label（辅助技术与测试定位）
	// 与 Tooltip 里，不再作为可见文字。每轮都按「当前模式的 Label」点击，
	// 因此 Label 没跟着状态更新时第二次点击就会失败。
	if err := tt.Click("播放模式：" + playModeLabel(q.Mode())); err != nil {
		t.Fatalf("点击模式按钮失败: %v", err)
	}
	tt.Frame()
	if q.Mode() != PlayModeLoop {
		t.Fatalf("第一次点击后模式 = %q, want %q", q.Mode(), PlayModeLoop)
	}
	for _, want := range []string{PlayModeSingle, PlayModeShuffle, PlayModeSequence} {
		if err := tt.Click("播放模式：" + playModeLabel(q.Mode())); err != nil {
			t.Fatalf("点击模式按钮失败: %v", err)
		}
		tt.Frame()
		if q.Mode() != want {
			t.Fatalf("点击后模式 = %q, want %q", q.Mode(), want)
		}
		if s.playMode != want {
			t.Fatalf("界面副本 = %q, want %q", s.playMode, want)
		}
	}
	if len(saved) != 4 {
		t.Fatalf("每次切换都应落盘: %v", saved)
	}
	if saved[0] != PlayModeLoop || saved[3] != PlayModeSequence {
		t.Fatalf("落盘顺序不符: %v", saved)
	}
}

// 最小窗口（640×480）下播放栏仍是三段图标布局：模式按钮可点、不挤出窗口。
func TestPlayerBarModeButtonNarrowWindow(t *testing.T) {
	q := newLocalQueue(song("1", "一"))
	s := newTestShell(ShellDeps{Queue: q})
	tt := ui.NewTester(ShellView(s), 640, 480)
	tt.Frame()
	if err := tt.Click("播放模式：" + playModeLabel(q.Mode())); err != nil {
		t.Fatalf("窄窗口点击模式按钮失败: %v", err)
	}
	tt.Frame()
	if q.Mode() != PlayModeLoop {
		t.Fatalf("窄窗口点击后模式 = %q", q.Mode())
	}
	// 三段布局在最小窗口下不能被挤出可视区。
	for _, label := range []string{"上一首", "下一首", "队列 (1)", "歌词", "资料",
		"最小化", "最大化", "关闭窗口", "全局搜索", "刷新当前页"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("最小窗口下 %q 不可见", label)
		}
	}
}

// 未接入持久化时模式仍然生效，只给提示。
func TestCyclePlayModeWithoutPersistence(t *testing.T) {
	s := newTestShell(ShellDeps{Queue: newLocalQueue(song("1", "一"))})
	s.cyclePlayMode()
	if s.queue.Mode() != PlayModeLoop || s.playMode != PlayModeLoop {
		t.Fatalf("模式未切换: queue=%q shell=%q", s.queue.Mode(), s.playMode)
	}
	if !strings.Contains(s.notice, "只在本次运行生效") {
		t.Fatalf("缺持久化时应提示: %q", s.notice)
	}
}

// 保存失败：模式照样生效，提示里给原因。
func TestCyclePlayModeSaveError(t *testing.T) {
	s := newTestShell(ShellDeps{
		Queue:        newLocalQueue(song("1", "一")),
		SavePlayMode: func(string) error { return errors.New("磁盘只读") },
	})
	s.cyclePlayMode()
	if s.queue.Mode() != PlayModeLoop {
		t.Fatalf("保存失败也应切模式: %q", s.queue.Mode())
	}
	if !strings.Contains(s.notice, "磁盘只读") {
		t.Fatalf("提示应含原因: %q", s.notice)
	}
}

// 启动时从偏好回显模式，并落到队列上（自动续播也走这份状态）。
func TestNewShellRestoresPlayMode(t *testing.T) {
	q := newLocalQueue(song("1", "一"))
	s := newTestShell(ShellDeps{
		Queue:        q,
		LoadPlayMode: func() (string, error) { return "shuffle", nil },
	})
	if s.playMode != PlayModeShuffle {
		t.Fatalf("界面模式 = %q", s.playMode)
	}
	if q.Mode() != PlayModeShuffle {
		t.Fatalf("队列模式 = %q", q.Mode())
	}

	bad := newTestShell(ShellDeps{
		Queue:        newLocalQueue(),
		LoadPlayMode: func() (string, error) { return "nonsense", nil },
	})
	if bad.playMode != PlayModeSequence || bad.queue.Mode() != PlayModeSequence {
		t.Fatalf("坏值应回落顺序: shell=%q queue=%q", bad.playMode, bad.queue.Mode())
	}

	failed := newTestShell(ShellDeps{
		Queue:        newLocalQueue(),
		LoadPlayMode: func() (string, error) { return "", errors.New("读失败") },
	})
	if failed.playMode != PlayModeSequence {
		t.Fatalf("读取失败应回落顺序: %q", failed.playMode)
	}
}

// 队列上已有的非顺序模式优先于偏好（main.go 可能先设过）。
func TestNewShellPrefersQueueMode(t *testing.T) {
	q := newLocalQueue(song("1", "一"))
	q.SetMode(PlayModeSingle)
	s := newTestShell(ShellDeps{
		Queue:        q,
		LoadPlayMode: func() (string, error) { return "loop", nil },
	})
	if s.playMode != PlayModeSingle {
		t.Fatalf("应以队列模式为准: %q", s.playMode)
	}
}

// Ctrl+M 循环切换模式。
func TestShortcutCyclesPlayMode(t *testing.T) {
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	s := newTestShell(ShellDeps{Queue: q, Player: &fakePlayer{}})
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	tt.Key(ui.Ctrl, ui.KeyM)
	tt.Frame()
	if q.Mode() != PlayModeLoop {
		t.Fatalf("Ctrl+M 后模式 = %q", q.Mode())
	}
	tt.Key(ui.Ctrl, ui.KeyM)
	tt.Frame()
	if q.Mode() != PlayModeSingle {
		t.Fatalf("第二次 Ctrl+M 后模式 = %q", q.Mode())
	}
}

func TestShortcutBindingForPlayMode(t *testing.T) {
	if got := shortcutActionFor(ui.Ctrl, ui.KeyM); got != shortcutCyclePlayMode {
		t.Fatalf("Ctrl+M = %v, want shortcutCyclePlayMode", got)
	}
	// 单键 M 不占用（输入法/输入框里要用）。
	if got := shortcutActionFor(0, ui.KeyM); got != shortcutNone {
		t.Fatalf("单键 M 不应绑定: %v", got)
	}
}

// syncShell 构造一个「播放不落网络、可等待」的 Shell。
//
// playSong 会起 goroutine 调 deps.Play，再用 deps.Update 回到 UI 线程；
// Tester 里 Update 默认直接执行，于是 applyPlay 跑在 worker 上。测试要断言
// Shell 状态就必须等它结束，否则读 s.playErr/playGen 与写方并发（-race 会报）。
// 这里让 Update 先执行 fn 再关闭本次完成信号，测试用 waitPlay 收口。
func syncShell(t *testing.T, deps ShellDeps) (*Shell, func()) {
	t.Helper()
	done := make(chan struct{}, 16)
	deps.Play = func(context.Context, domain.SearchSong) error { return nil }
	deps.Update = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	s := newTestShell(deps)
	return s, func() {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("等待播放回调超时")
		}
	}
}

// 列表循环下播到队尾不报「已经是最后一首」。
func TestNextSongInLoopModeWraps(t *testing.T) {
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	s, waitPlay := syncShell(t, ShellDeps{Queue: q})
	s.playMode = PlayModeLoop
	q.SetMode(PlayModeLoop)
	if !q.SetIndex(1) {
		t.Fatal("SetIndex 失败")
	}
	s.nextSong()
	waitPlay()
	if q.Index() != 0 {
		t.Fatalf("列表循环应回到首曲: %d", q.Index())
	}
	if s.playErr != "" {
		t.Fatalf("不应报错: %q", s.playErr)
	}
}

// 单曲循环下 Next 停在当前曲，nextSong 重播同一首。
func TestNextSongInSingleModeReplaysCurrent(t *testing.T) {
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	s, waitPlay := syncShell(t, ShellDeps{Queue: q})
	q.SetMode(PlayModeSingle)
	s.playMode = PlayModeSingle
	s.nextSong()
	waitPlay()
	if q.Index() != 0 || s.nowPlaying.ID != "1" {
		t.Fatalf("单曲循环应重播当前曲: idx=%d now=%q", q.Index(), s.nowPlaying.ID)
	}
	if s.playErr != "" {
		t.Fatalf("不应报错: %q", s.playErr)
	}
}

// 随机模式：一轮覆盖全部曲目，固定种子可复现。
func TestLocalQueueShuffleDeterministic(t *testing.T) {
	order := func() []string {
		q := newLocalQueue(song("0", "零"), song("1", "一"), song("2", "二"), song("3", "三"))
		q.SetMode(PlayModeShuffle)
		q.setRand(rand.New(rand.NewPCG(5, 6)))
		out := []string{q.Items()[q.Index()].ID}
		for i := 0; i < 3; i++ {
			s, ok := q.Next()
			if !ok {
				break
			}
			out = append(out, s.ID)
		}
		return out
	}
	a, b := order(), order()
	if strings.Join(a, ",") != strings.Join(b, ",") {
		t.Fatalf("同种子顺序不同: %v vs %v", a, b)
	}
	if len(a) != 4 {
		t.Fatalf("一轮应覆盖 4 首: %v", a)
	}
	seen := map[string]bool{}
	for _, id := range a {
		if seen[id] {
			t.Fatalf("一轮内重复 %q: %v", id, a)
		}
		seen[id] = true
	}
}

// peekNext 只预测不消费随机状态，顺序/循环/单曲都要给对。
func TestPeekNextByMode(t *testing.T) {
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	s := newTestShell(ShellDeps{Queue: q})

	q.SetMode(PlayModeSequence)
	if got, ok := s.peekNext(); !ok || got.ID != "2" {
		t.Fatalf("顺序模式应预测第 2 首: %+v ok=%v", got, ok)
	}
	q.SetIndex(1)
	if _, ok := s.peekNext(); ok {
		t.Fatal("顺序模式末曲不应预测下一首")
	}

	q.SetMode(PlayModeLoop)
	if got, ok := s.peekNext(); !ok || got.ID != "1" {
		t.Fatalf("列表循环应预测首曲: %+v ok=%v", got, ok)
	}

	q.SetMode(PlayModeSingle)
	if got, ok := s.peekNext(); !ok || got.ID != "2" {
		t.Fatalf("单曲循环应预测当前曲: %+v ok=%v", got, ok)
	}

	q.SetMode(PlayModeShuffle)
	if _, ok := s.peekNext(); ok {
		t.Fatal("随机模式不预测（避免消费随机状态）")
	}
}

// 迷你播放器也有模式按钮（窄窗格，只显示短标签）。
func TestMiniViewModeButtonCycles(t *testing.T) {
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	s := newTestShell(ShellDeps{Queue: q, Player: &fakePlayer{}})
	tt := ui.NewTester(MiniView(s), 380, 168)
	tt.Frame()
	if !tt.HasText("顺序") {
		t.Fatal("迷你播放器未显示模式标签")
	}
	if err := tt.Click("顺序"); err != nil {
		t.Fatalf("点击迷你模式按钮失败: %v", err)
	}
	tt.Frame()
	if q.Mode() != PlayModeLoop || !tt.HasText("列表循环") {
		t.Fatalf("迷你播放器切模式失败: %q", q.Mode())
	}
}

// 播放栏「下一首」按钮在列表循环下环绕、在单曲循环下重播当前曲。
func TestPlayerBarNextButtonRespectsMode(t *testing.T) {
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	s, waitPlay := syncShell(t, ShellDeps{Queue: q, Player: &fakePlayer{}})
	q.SetMode(PlayModeLoop)
	s.playMode = PlayModeLoop
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	// 先跳到末曲，再点「下一首」应回到首曲。
	if !q.SetIndex(1) {
		t.Fatal("SetIndex 失败")
	}
	tt.Frame()
	if err := tt.Click("下一首"); err != nil {
		t.Fatalf("点击下一首失败: %v", err)
	}
	waitPlay()
	tt.Frame()
	if q.Index() != 0 || s.nowPlaying.ID != "1" {
		t.Fatalf("列表循环点下一首应回到首曲: idx=%d now=%q", q.Index(), s.nowPlaying.ID)
	}

	// 单曲循环：点下一首仍停在当前曲。
	q.SetMode(PlayModeSingle)
	s.playMode = PlayModeSingle
	tt.Frame()
	if err := tt.Click("下一首"); err != nil {
		t.Fatalf("点击下一首失败: %v", err)
	}
	waitPlay()
	tt.Frame()
	if q.Index() != 0 || s.nowPlaying.ID != "1" {
		t.Fatalf("单曲循环点下一首应重播当前曲: idx=%d now=%q", q.Index(), s.nowPlaying.ID)
	}
}
