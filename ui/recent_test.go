package ui

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func recentRow(id, title string, at time.Time, hasMeta bool) RecentPlayRow {
	row := RecentPlayRow{Song: song(id, title), PlayedAt: at, HasMeta: hasMeta}
	if !hasMeta {
		row.Song = song("", "")
		row.Song.ID = id
		row.Song.Title = ""
		row.Song.Artists = nil
	}
	return row
}

func TestRecentPageStates(t *testing.T) {
	// loading：显示加载中。
	loading := newTestShell(ShellDeps{})
	loading.page = pageRecent
	loading.recentState = stateLoading
	tt := ui.NewTester(ShellView(loading), 900, 600)
	tt.Frame()
	if !tt.HasText("加载中") {
		t.Fatal("loading 态未显示「加载中」")
	}

	// empty：空态写原因 + 下一步，不写「暂无数据」。
	empty := newTestShell(ShellDeps{})
	empty.page = pageRecent
	empty.recentState = stateEmpty
	tt = ui.NewTester(ShellView(empty), 900, 600)
	tt.Frame()
	if !tt.HasText("还没有播放记录") || !tt.HasText("去搜索或发现页") {
		t.Fatal("空态文案缺少原因/下一步")
	}
	if tt.HasText("暂无数据") {
		t.Fatal("空态不应写「暂无数据」")
	}

	// error：只给简要原因。
	errored := newTestShell(ShellDeps{})
	errored.page = pageRecent
	errored.recentState = stateError
	errored.recentErr = "网络连接失败"
	tt = ui.NewTester(ShellView(errored), 900, 600)
	tt.Frame()
	if !tt.HasText("加载失败") || !tt.HasText("网络连接失败") {
		t.Fatal("error 态未显示简要原因")
	}

	// unavailable：依赖未接线。
	unavailable := newTestShell(ShellDeps{})
	unavailable.page = pageRecent
	unavailable.loadRecent() // RecentPlays 为 nil → stateUnavailable
	if unavailable.recentState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", unavailable.recentState)
	}
	tt = ui.NewTester(ShellView(unavailable), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入最近播放服务") {
		t.Fatal("unavailable 态未提示未接入")
	}
}

func TestRecentPageShowsPlaceholderForMissingMeta(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageRecent
	s.recentState = stateLoaded
	s.recentRows = []RecentPlayRow{
		recentRow("1", "晴天", time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local), true),
		recentRow("2", "", time.Date(2020, 1, 2, 12, 0, 0, 0, time.Local), false),
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("晴天") {
		t.Fatal("有元数据的行未显示歌名")
	}
	if !tt.HasText("未知曲目") {
		t.Fatal("缺失元数据应显示占位「未知曲目」，而不是整页失败")
	}
}

func TestRecentClearHistoryNeedsConfirmation(t *testing.T) {
	var called int32
	s := newTestShell(ShellDeps{
		ClearPlayHistory: func() error { atomic.AddInt32(&called, 1); return nil },
	})
	s.page = pageRecent
	s.recentState = stateLoaded
	s.recentRows = []RecentPlayRow{
		recentRow("1", "晴天", time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local), true),
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("清空历史") {
		t.Fatal("加载后应有「清空历史」按钮")
	}

	if err := tt.Click("清空历史"); err != nil {
		t.Fatalf("点击清空历史失败: %v", err)
	}
	tt.Frame()
	if !s.recentClearConfirm {
		t.Fatal("点一次「清空历史」应进入二次确认，不能直接清空")
	}
	if atomic.LoadInt32(&called) != 0 {
		t.Fatal("二次确认前不应真正调用清空")
	}
	if len(s.recentRows) != 1 {
		t.Fatal("确认前记录不应消失")
	}
	if !tt.HasText("确认清空") || !tt.HasText("取消") {
		t.Fatal("二次确认应显示「确认清空」与「取消」")
	}

	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	tt.Frame()
	if s.recentClearConfirm {
		t.Fatal("取消后应退出二次确认")
	}
	if atomic.LoadInt32(&called) != 0 {
		t.Fatal("取消后不应清空")
	}
	if len(s.recentRows) != 1 {
		t.Fatal("取消后记录不应消失")
	}
}

func TestRecentClearHistoryExecutes(t *testing.T) {
	// Update 只把闭包投递到通道，由测试在自身 goroutine 上执行，避免 -race 竞态。
	updates := make(chan func(), 8)
	var called int32
	s := newTestShell(ShellDeps{
		ClearPlayHistory: func() error { atomic.AddInt32(&called, 1); return nil },
		Update:           func(fn func()) { updates <- fn },
	})
	s.page = pageRecent
	s.recentState = stateLoaded
	s.recentRows = []RecentPlayRow{
		recentRow("1", "晴天", time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local), true),
	}

	s.clearHistory()
	if s.recentState != stateLoading {
		t.Fatalf("清空中应为 loading，实际 %v", s.recentState)
	}
	var fn func()
	select {
	case fn = <-updates:
	case <-time.After(2 * time.Second):
		t.Fatal("清空未在超时内完成")
	}
	fn() // 执行 applyClear（测试 goroutine 上，无竞态）
	if got := atomic.LoadInt32(&called); got != 1 {
		t.Fatalf("ClearPlayHistory 应调用一次，实际 %d", got)
	}
	if s.recentState != stateEmpty || len(s.recentRows) != 0 {
		t.Fatalf("清空后应为空态：state=%v rows=%d", s.recentState, len(s.recentRows))
	}
}

func TestRecentClickRowPlays(t *testing.T) {
	s := newTestShell(ShellDeps{Queue: newLocalQueue()})
	s.page = pageRecent
	s.recentState = stateLoaded
	s.recentRows = []RecentPlayRow{
		recentRow("1", "晴天", time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local), true),
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()

	// 行文案：歌名 · 歌手 · 相对时间（2020 年的记录回落绝对日期）。
	if err := tt.Click("晴天  ·  歌手  ·  2020-01-01"); err != nil {
		t.Fatalf("点击最近播放行失败: %v", err)
	}
	tt.Frame()
	if s.queue.Len() != 1 || s.queue.Index() != 0 {
		t.Fatalf("点行后队列状态：len=%d idx=%d", s.queue.Len(), s.queue.Index())
	}
	if !s.hasPlaying || s.nowPlaying.ID != "1" {
		t.Fatalf("点行后当前项 = %+v，want ID=1", s.nowPlaying)
	}
}

func TestFormatPlayedAt(t *testing.T) {
	now := time.Date(2024, 5, 10, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		at   time.Time
		want string
	}{
		{now.Add(-30 * time.Second), "刚刚"},
		{now.Add(-3 * time.Minute), "3 分钟前"},
		{now.Add(-2 * time.Hour), "2 小时前"},
		{now.Add(-3 * 24 * time.Hour), "3 天前"},
		{time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local), "2020-01-01"},
		{now.Add(time.Minute), "刚刚"}, // 未来时间按刚刚
		{time.Time{}, ""},
	}
	for _, c := range cases {
		if got := formatPlayedAt(c.at, now); got != c.want {
			t.Errorf("formatPlayedAt(%v) = %q, want %q", c.at, got, c.want)
		}
	}
}
