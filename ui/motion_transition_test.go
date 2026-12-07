package ui

// 过渡中间帧断言：700ms 底色渐变与歌词 300ms 变淡/模糊。
//
// 只读产品行为，不改产品代码；用 Tester 的时钟在过渡半程采样。

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func colorAt(img *image.RGBA, x, y int) uint32 {
	c := img.RGBAAt(x, y)
	return uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
}

// rectMeanLuma 返回矩形内像素亮度的平均值；歌词文字越暗/越模糊，均值越低。
func rectMeanLuma(img *image.RGBA, r ui.Rect) float32 {
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W), int(r.Y+r.H)
	b := img.Bounds()
	x0, y0 = max(x0, b.Min.X), max(y0, b.Min.Y)
	x1, y1 = min(x1, b.Max.X), min(y1, b.Max.Y)
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	var sum float32
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			sum += 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
		}
	}
	return sum / float32((x1-x0)*(y1-y0))
}

// rectBrightCount 返回矩形内亮度超过 threshold 的像素数；文字越亮越多。
// 暗色背景均值约 50，阈值 80 只把高不透明度的文字算进来。
func rectBrightCount(img *image.RGBA, r ui.Rect, threshold float32) int {
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W), int(r.Y+r.H)
	b := img.Bounds()
	x0, y0 = max(x0, b.Min.X), max(y0, b.Min.Y)
	x1, y1 = min(x1, b.Max.X), min(y1, b.Max.Y)
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if 0.299*float32(c.R)+0.587*float32(c.G)+0.114*float32(c.B) > threshold {
				n++
			}
		}
	}
	return n
}

// TestBackdropColorTransitionMidpoint：改强调色让侧栏/内容底色渐变，
// 在 ~350ms 采样：既不是旧色，也不是新色。
func TestBackdropColorTransitionMidpoint(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.themeMode = 2 // 暗色，颜色差异更清楚
	s.accentHex = "#e11d48"
	tt := ui.NewTesterWith(ShellView(s), 1200, 800, ui.TesterOptions{Dark: true})
	tt.Frame()
	oldSide := colorAt(tt.Image(), 4, 300)
	oldPanel := colorAt(tt.Image(), 1195, 300)

	s.accentHex = "#22c55e"
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	midSide := colorAt(tt.Image(), 4, 300)
	midPanel := colorAt(tt.Image(), 1195, 300)

	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	newSide := colorAt(tt.Image(), 4, 300)
	newPanel := colorAt(tt.Image(), 1195, 300)

	t.Logf("side old=%08x mid=%08x new=%08x", oldSide, midSide, newSide)
	t.Logf("panel old=%08x mid=%08x new=%08x", oldPanel, midPanel, newPanel)
	if oldSide == newSide {
		t.Fatal("侧栏底色没有变化，测试前提不成立")
	}
	if midSide == oldSide || midSide == newSide {
		t.Fatalf("侧栏 350ms 处瞬间跳到端点：old=%08x mid=%08x new=%08x", oldSide, midSide, newSide)
	}
	if oldPanel == newPanel {
		t.Fatal("内容区底色没有变化，测试前提不成立")
	}
	if midPanel == oldPanel || midPanel == newPanel {
		t.Fatalf("内容区 350ms 处瞬间跳到端点：old=%08x mid=%08x new=%08x", oldPanel, midPanel, newPanel)
	}
}

// lyricTransitionTester 造一个只看歌词的 Tester：只渲染 npLyricColumn，不建整页。
// 歌词用 ASCII：本测试只量墨迹亮度/像素数，不依赖中文字体（CI 的 runner 没有）。
func lyricTransitionTester(t *testing.T) (*ui.Tester, *fakeAnalysisPlayer) {
	t.Helper()
	s, p := npTestShell(t, ShellDeps{})
	lines := []LyricLine{
		{At: 0, Text: "first line"},
		{At: 10 * time.Second, Text: "second line"},
		{At: 20 * time.Second, Text: "third line"},
		{At: 30 * time.Second, Text: "fourth line"},
		{At: 40 * time.Second, Text: "fifth line"},
	}
	s.lyricDoc = &LyricDoc{Lines: lines}
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	s.npOpen = true
	s.npTab = npTabLyrics
	p.pos = 1 * time.Second
	white := ui.RGBA(255, 255, 255, 1)
	accent := ui.Hex("#ff5b6e")
	view := func(c *ui.Context) {
		ui.Column(c).FillWidth().FillHeight().Background(ui.RGBA(10, 10, 12, 255)).Children(func() {
			s.npLyricColumn(c, s.player.Position(), accent, 600, white)
		})
	}
	tt := ui.NewTester(view, 600, 600)
	// 等第一行聚焦结束。
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	return tt, p
}

// TestLyricFadeBlurTransitionMidpoint：让当前行从第 0 行变成距当前 4 行，
// 在 50ms 采样：亮度与高亮像素数都在起点与终点之间。
//
// 歌词用 ASCII：这里量的是字形墨迹的亮度与高亮像素，与哪种文字无关；CI 的
// ubuntu runner 没装中文字体，用中文会一个字形都画不出来（墨迹恒为 0）。
func TestLyricFadeBlurTransitionMidpoint(t *testing.T) {
	tt, p := lyricTransitionTester(t)

	start, ok := tt.Find("first line")
	if !ok {
		t.Fatalf("first line 缺失：%q", tt.Texts())
	}
	startL := rectMeanLuma(tt.Image(), start)
	startB := rectBrightCount(tt.Image(), start, 80)

	p.pos = 41 * time.Second
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	mid, ok := tt.Find("first line")
	if !ok {
		t.Fatalf("过渡中 first line 缺失：%q", tt.Texts())
	}
	midL := rectMeanLuma(tt.Image(), mid)
	midB := rectBrightCount(tt.Image(), mid, 80)

	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	end, ok := tt.Find("first line")
	if !ok {
		t.Fatalf("落定后 first line 缺失：%q", tt.Texts())
	}
	endL := rectMeanLuma(tt.Image(), end)
	endB := rectBrightCount(tt.Image(), end, 80)

	t.Logf("lyric luma start=%.2f mid=%.2f end=%.2f", startL, midL, endL)
	t.Logf("lyric bright start=%d mid=%d end=%d", startB, midB, endB)
	if startL <= endL {
		t.Fatalf("第一行没有变淡：start=%.2f end=%.2f", startL, endL)
	}
	if midL >= startL || midL <= endL {
		t.Fatalf("50ms 亮度不在起终点之间：start=%.2f mid=%.2f end=%.2f", startL, midL, endL)
	}
	if startB <= endB {
		t.Fatalf("第一行高亮像素没有减少：start=%d end=%d", startB, endB)
	}
	if midB >= startB || midB <= endB {
		t.Fatalf("50ms 高亮像素数不在起终点之间：start=%d mid=%d end=%d", startB, midB, endB)
	}
}
