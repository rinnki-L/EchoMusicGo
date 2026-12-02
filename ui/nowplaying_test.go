package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNowPlayingBackdropsNineScenes(t *testing.T) {
	if len(npBackdropNames) != 8 {
		t.Fatalf("背景数 = %d, want 8", len(npBackdropNames))
	}
	base := ui.Hex("#885577")
	for i := range npBackdropNames {
		g := npBackdrop(base, i)
		if len(g.Stops) != 3 {
			t.Errorf("场景 %d 渐层节点数 = %d, want 3", i, len(g.Stops))
		}
	}
}

func TestNowPlayingOpenCloseAndCycle(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.toggleNowPlaying()
	if !s.npOpen {
		t.Fatal("toggle 未打开 Now Playing")
	}
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("正在播放") || !tt.HasText("烟雾") {
		t.Fatalf("Now Playing 未渲染：%q", tt.Texts())
	}
	// Cloudy 的背景是在菜单里选的：点当前场景胶囊 → 菜单里点下一景。
	for i := 0; i < len(npBackdropNames); i++ {
		name := npBackdropNames[s.npBackground]
		next := npBackdropNames[(i+1)%len(npBackdropNames)]
		if err := tt.Click(name); err != nil {
			t.Fatalf("打开 %q 场景菜单失败：%v", name, err)
		}
		tt.Frame()
		if err := tt.Click(next); err != nil {
			t.Fatalf("选择 %q 失败：%v", next, err)
		}
		tt.Frame()
	}
	if s.npBackground != 0 {
		t.Fatalf("循环一圈后背景下标 = %d, want 0", s.npBackground)
	}
	s.closeNowPlaying()
	if s.npOpen {
		t.Fatal("close 未关闭 Now Playing")
	}
}

func TestNowPlayingLyricsEmptyState(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		s.npLyrics(c, 0, c.Theme().Accent)
	}, 400, 120)
	tt.Frame()
	if !tt.HasText("暂无歌词") {
		t.Fatalf("无歌词时应给提示：%q", tt.Texts())
	}
}
