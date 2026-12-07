package ui

// 批次 4：播放页从播放栏长成整窗、歌词当前行聚焦的断言。

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNPMorphGeometry(t *testing.T) {
	x, y, w, h, r := npMorphGeometry(1000, 700, 0)
	if x != 14 || y != 700-12-80 || w != 1000-28 || h != 80 || r != 40 {
		t.Fatalf("胶囊起点 = (%.1f,%.1f %.1fx%.1f r%.1f)，want (14,608 972x80 r40)",
			x, y, w, h, r)
	}
	x, y, w, h, r = npMorphGeometry(1000, 700, 1)
	if x != 0 || y != 0 || w != 1000 || h != 700 || r != 0 {
		t.Fatalf("整窗终点 = (%.1f,%.1f %.1fx%.1f r%.1f)，want (0,0 1000x700 r0)",
			x, y, w, h, r)
	}
}

func TestNowPlayingMorphOpenClose(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if _, ok := npMorphStates[s]; !ok {
		t.Fatal("首帧没有初始化播放页 morph")
	}
	s.toggleNowPlaying()
	tt.Frame()
	if k := npMorphStates[s].k; k != 0 {
		t.Fatalf("打开首帧应在播放栏胶囊，得到 k=%.2f", k)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if k := npMorphStates[s].k; k <= 0 || k >= 1 {
		t.Fatalf("打开 200ms 应停在半途，得到 k=%.2f", k)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if k := npMorphStates[s].k; k != 1 {
		t.Fatalf("打开落定应为整窗，得到 k=%.2f", k)
	}
	s.closeNowPlaying()
	tt.Frame()
	if k := npMorphStates[s].k; k != 1 {
		t.Fatalf("关闭首帧应从整窗开始，得到 k=%.2f", k)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if k := npMorphStates[s].k; k <= 0 || k >= 1 {
		t.Fatalf("关闭 250ms 应停在半途，得到 k=%.2f", k)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if s.npOpen || s.npClosing {
		t.Fatalf("关闭落定后应退出播放页：open=%v closing=%v", s.npOpen, s.npClosing)
	}
}

func TestLyricFocusSpansLightSequentially(t *testing.T) {
	line := LyricLine{Text: "晴天"}
	white := ui.Hex("#ffffff")
	accent := ui.Hex("#ff5b6e")
	first := lyricFocusSpans(line, 0, white, accent, 0, "")
	if len(first) != 2 {
		t.Fatalf("逐字 spans 数量 = %d，want 2", len(first))
	}
	if first[0].Color.A <= first[1].Color.A {
		t.Fatalf("首字应先点亮：A=%d vs %d", first[0].Color.A, first[1].Color.A)
	}
	all := lyricFocusSpans(line, 0, white, accent, 200*time.Millisecond, "")
	if all[0].Color.A != all[1].Color.A {
		t.Fatalf("200ms 后整行都应点亮：%v vs %v", all[0].Color, all[1].Color)
	}
}

func TestLyricDimByDistance(t *testing.T) {
	if lyricDimAt(1) <= lyricDimAt(2) || lyricDimAt(2) <= lyricDimAt(3) ||
		lyricDimAt(3) <= lyricDimAt(4) {
		t.Fatalf("距离越远应越淡：%.2f %.2f %.2f %.2f",
			lyricDimAt(1), lyricDimAt(2), lyricDimAt(3), lyricDimAt(4))
	}
}

func TestNPFlyCoverMidpoint(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	s.toggleNowPlaying()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	mid, ok := tt.Find("封面飞行")
	if !ok {
		t.Fatalf("200ms 没有飞行封面：%q", tt.Texts())
	}
	start := npFlyCoverRect(1100, 720, 0)
	end := npFlyCoverRect(1100, 720, 1)
	near := func(a, b ui.Rect) bool {
		return npAbs32(a.X-b.X) < 0.6 && npAbs32(a.Y-b.Y) < 0.6 &&
			npAbs32(a.W-b.W) < 0.6 && npAbs32(a.H-b.H) < 0.6
	}
	if near(mid, start) || near(mid, end) {
		t.Fatalf("200ms 封面在起点或终点：mid=%+v start=%+v end=%+v", mid, start, end)
	}
	if mid.X <= start.X || mid.X >= end.X || mid.W <= start.W || mid.W >= end.W {
		t.Fatalf("200ms 封面矩形不在起终点之间：mid=%+v start=%+v end=%+v", mid, start, end)
	}
	if mid.Y >= start.Y || mid.Y <= end.Y {
		t.Fatalf("200ms 封面 Y 不在起终点之间：mid=%+v start=%+v end=%+v", mid, start, end)
	}
}
