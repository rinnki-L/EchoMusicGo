package ui

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFormatListenDuration(t *testing.T) {
	cases := []struct {
		ms   int64
		want string
	}{
		{0, "0 分钟"},
		{30_000, "< 1 分钟"},
		{60_000, "1 分钟"},
		{3_600_000, "1 小时"},
		{3_900_000, "1 小时 5 分"},
	}
	for _, c := range cases {
		if got := formatListenDuration(c.ms); got != c.want {
			t.Errorf("formatListenDuration(%d)=%q, want %q", c.ms, got, c.want)
		}
	}
}

func TestStatsPageStates(t *testing.T) {
	// loading：显示骨架标签。
	loading := newTestShell(ShellDeps{})
	loading.page = pageStats
	loading.statsState = stateLoading
	tt := ui.NewTester(ShellView(loading), 900, 600)
	tt.Frame()
	if !tt.HasText("听歌统计加载中") {
		t.Fatal("loading 态未显示加载提示")
	}

	// empty：空态写原因 + 下一步。
	empty := newTestShell(ShellDeps{})
	empty.page = pageStats
	empty.statsState = stateEmpty
	tt = ui.NewTester(ShellView(empty), 900, 600)
	tt.Frame()
	if !tt.HasText("还没有播放统计") {
		t.Fatal("空态文案缺少原因/下一步")
	}

	// error：只给简要原因。
	errored := newTestShell(ShellDeps{})
	errored.page = pageStats
	errored.statsState = stateError
	errored.statsErr = "网络连接失败"
	tt = ui.NewTester(ShellView(errored), 900, 600)
	tt.Frame()
	if !tt.HasText("加载失败") || !tt.HasText("网络连接失败") {
		t.Fatal("error 态未显示简要原因")
	}

	// unavailable：依赖未接线。
	unavail := newTestShell(ShellDeps{})
	unavail.page = pageStats
	unavail.loadStats() // Stats 为 nil
	if unavail.statsState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", unavail.statsState)
	}
	tt = ui.NewTester(ShellView(unavail), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入听歌统计服务") {
		t.Fatal("unavailable 态未提示未接入")
	}
}

func TestStatsPageShowsTotalsAndTopSong(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageStats
	s.statsState = stateLoaded
	s.statsTab = 0
	s.statsData = &StatsOverview{
		Week: StatsWindow{
			TotalPlays:      3,
			TotalListenedMS: 180_000,
			TopSongs:        []StatEntry{{Title: "晴天", Subtitle: "周杰伦", PlayCount: 3}},
		},
		All: StatsWindow{TotalPlays: 5, TotalListenedMS: 600_000},
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("3 次") || !tt.HasText("3 分钟") {
		t.Fatal("概览未显示本周次数/时长")
	}
	if !tt.HasText("晴天") || !tt.HasText("最常听歌曲") {
		t.Fatal("未显示歌曲榜")
	}
}

func TestStatsApplyEmptyAndError(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.statsGen = 1
	s.applyStats(1, &StatsOverview{}, nil)
	if s.statsState != stateEmpty {
		t.Fatalf("零播放应进入空态，实际 %v", s.statsState)
	}
	s.statsGen = 2
	s.applyStats(2, nil, errors.New("boom"))
	if s.statsState != stateError {
		t.Fatalf("错误应进入 error 态，实际 %v", s.statsState)
	}
}

func TestStatsToggleWindow(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageStats
	s.statsState = stateLoaded
	s.statsData = &StatsOverview{
		Week: StatsWindow{TotalPlays: 1, TopSongs: []StatEntry{{Title: "本周歌", PlayCount: 1}}},
		All:  StatsWindow{TotalPlays: 9, TopSongs: []StatEntry{{Title: "全部歌", PlayCount: 9}}},
	}
	s.statsTab = 1 // 全部
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("全部歌") || !tt.HasText("9 次") {
		t.Fatal("切到全部窗口后应显示全部数据")
	}
	if tt.HasText("本周歌") {
		t.Fatal("全部窗口不应显示本周歌")
	}
}

func TestStatRangeLabel(t *testing.T) {
	if got := statRangeLabel(StatsWindow{}); got != "全部时间" {
		t.Fatalf("零值应显示全部时间, got %q", got)
	}
	since := time.Date(2026, 12, 21, 0, 0, 0, 0, time.Local)
	if got := statRangeLabel(StatsWindow{Since: since}); got != "自 2026-12-21 起" {
		t.Fatalf("本周范围文案不符: %q", got)
	}
}
