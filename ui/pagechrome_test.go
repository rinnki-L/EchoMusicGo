package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 页面骨架（阶段四）：标题 24 semibold + 副标题 12 secondary，正文滚动
// 容器与图标动作。这里用帧测试钉住三类语义：字号层级、滚动归属、图标按钮。

func TestPageHeaderIconButtonAndTooltip(t *testing.T) {
	clicks := 0
	view := func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Column(c).Fill().Padding(0, PageInset).Children(func() {
			pageHeader(c, "骨架标题", "骨架副标题", func() {
				if iconButton(c, iconRefresh, "刷新", "刷新骨架页").Clicked() {
					clicks++
				}
			})
			pageScroll(c, 12, func() {
				for i := 0; i < 40; i++ {
					ui.Text(c, fmt.Sprintf("行 %02d", i))
				}
			})
		})
	}
	tt := ui.NewTester(view, 640, 420)
	tt.Frame()

	if !tt.HasText("骨架标题") || !tt.HasText("骨架副标题") {
		t.Fatalf("标题区未渲染：%q", tt.Texts())
	}
	title, ok := tt.Find("骨架标题")
	if !ok || title.H < TitleSize {
		t.Fatalf("标题字号不足 %v：%+v", TitleSize, title)
	}
	sub, ok := tt.Find("骨架副标题")
	if !ok || sub.H >= TitleSize || sub.Y <= title.Y {
		t.Fatalf("副标题层级/位置不对：title=%+v sub=%+v", title, sub)
	}

	// 图标按钮：label 仍是「刷新」，但盒子是 28×28 的方形，不是文字按钮。
	refresh, ok := tt.Find("刷新")
	if !ok || refresh.W > 32 || refresh.H > 32 {
		t.Fatalf("刷新应为图标按钮：%+v", refresh)
	}
	// Tooltip 用的是与 label 不同的文案，hover 后能读到（阶段二同一套 iconButton）。
	tt.Move(refresh.X+refresh.W/2, refresh.Y+refresh.H/2)
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("刷新骨架页") {
		t.Fatalf("图标按钮未显示 tooltip：%q", tt.Texts())
	}
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("点击图标按钮失败: %v", err)
	}
	if clicks != 1 {
		t.Fatalf("图标按钮点击次数 = %d, want 1", clicks)
	}
}

func TestPageScrollKeepsHeaderFixed(t *testing.T) {
	// 页面骨架的滚动语义：标题区在 Scroll 外固定，正文在 Scroll 内滚动。
	// label 的 Find 坐标是内容坐标（不随 scroll 变），所以用 TrackScroll
	// 直接读滚动量。
	var st ui.ScrollState
	view := func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Column(c).Fill().Padding(0, PageInset).Children(func() {
			pageHeader(c, "固定标题", "固定副标题")
			ui.Scroll(c).Fill().Grow(1).TrackScroll(&st).Children(func() {
				ui.Column(c).FillWidth().Gap(pageGap).Children(func() {
					for i := 0; i < 40; i++ {
						ui.Text(c, fmt.Sprintf("行 %02d", i))
					}
				})
			})
		})
	}
	tt := ui.NewTester(view, 640, 420)
	tt.Frame()

	title, ok := tt.Find("固定标题")
	if !ok {
		t.Fatal("未找到页面标题")
	}
	if st.MaxY <= 0 {
		t.Fatalf("正文应可滚动：MaxY=%v", st.MaxY)
	}
	tt.Scroll(320, 300, 0, 200)
	tt.Frame()
	tt.Frame()
	if st.Y <= 0 {
		t.Fatalf("滚轮后正文未滚动：Y=%v", st.Y)
	}
	titleAfter, _ := tt.Find("固定标题")
	if titleAfter.Y != title.Y {
		t.Fatalf("标题应固定在滚动区外：before Y=%v after Y=%v", title.Y, titleAfter.Y)
	}
}

func TestMainPagesShareHeaderSkeleton(t *testing.T) {
	cases := []struct {
		name     string
		page     page
		title    string
		subtitle string
		setup    func(*Shell)
	}{
		{"discover", pageDiscover, "发现", "发现下一首心动好歌", func(s *Shell) { s.discoveryStarted = true }},
		{"search", pageSearch, "搜索", "搜索歌曲、歌手与专辑", nil},
		{"library", pageLibrary, "我的歌单", "自建与收藏歌单", nil},
		{"recent", pageRecent, "最近播放", "本机与云端播放记录", nil},
		{"cloud", pageCloud, "云盘", "音乐云盘里的歌曲", nil},
		{"settings", pageSettings, "设置", "音质、音量、账号与窗口", nil},
		{"artists", pageArtists, "歌手", "按性别与曲风浏览", nil},
		{"personal-fm", pagePersonalFM, "私人 FM", "根据你的口味连续推荐", nil},
		{"album", pageAlbum, "测试专辑", "", func(s *Shell) { s.albumTitle = "测试专辑" }},
		{"artist", pageArtist, "测试歌手", "", func(s *Shell) { s.artistName = "测试歌手" }},
		{"tracks", pageTracks, "测试榜单", "测试副标题", func(s *Shell) {
			s.beginTracks("榜单", "测试榜单", "测试副标题")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestShell(ShellDeps{})
			s.page = tc.page
			if tc.setup != nil {
				tc.setup(s)
			}
			tt := ui.NewTester(ShellView(s), 960, 700)
			tt.Frame()
			if !tt.HasText(tc.title) {
				t.Fatalf("页面缺少标题 %q：%q", tc.title, tt.Texts())
			}
			if tc.subtitle != "" && !tt.HasText(tc.subtitle) {
				t.Fatalf("页面缺少副标题 %q：%q", tc.subtitle, tt.Texts())
			}
		})
	}
}

// TestDiscoverHeaderUsesIconRefresh 钉住发现页头部：标题区走 pageHeader，
// 「刷新」是图标按钮（label 仍保留给辅助技术与测试定位）。
func TestDiscoverHeaderUsesIconRefresh(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.discoveryStarted = true
	tt := ui.NewTester(ShellView(s), 960, 700)
	tt.Frame()
	if !tt.HasText("发现下一首心动好歌") {
		t.Fatalf("发现页缺少副标题：%q", tt.Texts())
	}
	if r, ok := tt.Find("刷新"); !ok || r.W > 32 || r.H > 32 {
		t.Fatalf("发现页「刷新」应为图标按钮：%+v ok=%v", r, ok)
	}
}
