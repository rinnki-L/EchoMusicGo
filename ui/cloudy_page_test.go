package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 页面骨架的 Cloudy 语义：区块标题字号层级、骨架块可见、空态文案与
// 分页底部自动取下一页。这里只钉住与状态无关的部分，页面接线另测。

func TestCloudySectionTypography(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Column(c).Fill().Padding(20).Children(func() {
			cloudySection(c, "官方榜单")
			cloudySectionLarge(c, "为你推荐")
		})
	}, 500, 300)
	tt.Frame()

	sec, ok := tt.Find("官方榜单")
	if !ok || sec.H < SectionSize {
		t.Fatalf("区块标题字号不足 %v：%+v", SectionSize, sec)
	}
	large, ok := tt.Find("为你推荐")
	if !ok || large.H <= sec.H {
		t.Fatalf("大区块标题应比区块标题大：sec=%+v large=%+v", sec, large)
	}
}

func TestCloudySkeletonRowsVisible(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Box(c).Fill().Padding(20).Children(func() {
			cloudySkeletonRows(c, pageShimmer(c), 3)
		})
	}, 500, 300)
	tt.Frame()

	// 首个占位封面块在 padding20 + 行 paddingX12 + 26 序号位 + gap14 之后，
	// 其中心应是骨架色而不是窗口底色。
	got := pixelAt(tt.Image(), 20+12+26+14+20, 46)
	bg := appTheme().Background
	if got == colorHex(bg) {
		t.Fatalf("骨架占位块未绘制：got %v, bg %v", got, colorHex(bg))
	}
}

func TestCloudyEmptyAndCentered(t *testing.T) {
	empty := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		cloudyEmpty(c, "这里还没有内容")
	}, 500, 300)
	empty.Frame()
	if !empty.HasText("这里还没有内容") {
		t.Fatalf("空态文案缺失：%q", empty.Texts())
	}

	clicked := false
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		cloudyCentered(c, "加载失败", func() { clicked = true })
	}, 500, 300)
	tt.Frame()
	if !tt.HasText("加载失败") {
		t.Fatalf("错误态文案缺失：%q", tt.Texts())
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("重试按钮不可点：%v", err)
	}
	if !clicked {
		t.Fatal("点重试未触发 retry")
	}
}

func TestGreetingAndCalendarHeading(t *testing.T) {
	cases := []struct {
		hour int
		want string
	}{
		{3, "夜深了"}, {8, "早上好"}, {12, "中午好"}, {16, "下午好"}, {21, "晚上好"},
	}
	for _, c := range cases {
		if got := greeting(time.Date(2026, 12, 2, c.hour, 0, 0, 0, time.Local)); got != c.want {
			t.Errorf("greeting(%d时) = %q, want %q", c.hour, got, c.want)
		}
	}

	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		s.discoveryGreeting(c)
	}, 600, 200)
	tt.Frame()
	// 未登录时标题是时段问候、副标题是日期；这里只钉日期确实出现。
	now := time.Now()
	date := fmt.Sprintf("%d月%d日", int(now.Month()), now.Day())
	if !tt.HasText(date) {
		t.Fatalf("日历标题缺少日期 %q：%q", date, tt.Texts())
	}
}

func TestCloudyPageFootLoadsNext(t *testing.T) {
	next := 0
	pg := &cloudyPaged{Loaded: true, More: true}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Column(c).Fill().Children(func() {
			cloudyPageFoot(c, pg, func() { next++ })
		})
	}, 500, 300)
	tt.Frame()
	tt.Frame()
	if next == 0 {
		t.Fatal("分页底部进入视野后应自动加载下一页")
	}

	pg.Loading = true
	before := next
	tt.Frame()
	if next != before {
		t.Fatal("加载中不应重复触发下一页")
	}
}
