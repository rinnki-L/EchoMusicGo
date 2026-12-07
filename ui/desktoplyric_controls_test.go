package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDesktopLyricAdjustSize(t *testing.T) {
	var saved []int
	s := newTestShell(ShellDeps{
		SaveDesktopLyricSize: func(size int) error { saved = append(saved, size); return nil },
	})
	s.desktopLyricSize = 30

	s.desktopLyricAdjustSize(2)
	if s.desktopLyricSize != 32 || len(saved) != 1 || saved[0] != 32 {
		t.Fatalf("放大后 size=%d saved=%v", s.desktopLyricSize, saved)
	}
	s.desktopLyricAdjustSize(-100)
	if s.desktopLyricSize != 16 {
		t.Fatalf("下限应为 16，实际 %d", s.desktopLyricSize)
	}
	s.desktopLyricAdjustSize(1000)
	if s.desktopLyricSize != 72 {
		t.Fatalf("上限应为 72，实际 %d", s.desktopLyricSize)
	}
	// 到边界后重复调整不应再落盘。
	before := len(saved)
	s.desktopLyricAdjustSize(10)
	if len(saved) != before {
		t.Fatalf("到上限仍写盘: %v", saved)
	}
}

func TestDesktopLyricCycleSkin(t *testing.T) {
	s := newTestShell(ShellDeps{SaveLyricSkin: func(string) error { return nil }})
	if s.lyricSkin != "cover" {
		t.Fatalf("默认皮肤 %q", s.lyricSkin)
	}
	s.desktopLyricCycleSkin()
	if s.lyricSkin != "mono" {
		t.Fatalf("第一次切换应到 mono，实际 %q", s.lyricSkin)
	}
	for i := 0; i < len(lyricSkins); i++ {
		s.desktopLyricCycleSkin()
	}
	if s.lyricSkin != "mono" {
		t.Fatalf("应循环回 mono，实际 %q", s.lyricSkin)
	}
}

func TestSetDesktopLyricStyle(t *testing.T) {
	var gotNext, gotBold bool
	var gotAlign int
	s := newTestShell(ShellDeps{SaveDesktopLyricStyle: func(next, bold bool, align int) error {
		gotNext, gotBold, gotAlign = next, bold, align
		return nil
	}})
	s.setDesktopLyricStyle(false, false, 2)
	if s.desktopLyricNextLine || s.desktopLyricBold || s.desktopLyricAlign != 2 {
		t.Fatalf("应用失败: next=%v bold=%v align=%d", s.desktopLyricNextLine, s.desktopLyricBold, s.desktopLyricAlign)
	}
	if gotNext || gotBold || gotAlign != 2 {
		t.Fatalf("未落盘: %v %v %d", gotNext, gotBold, gotAlign)
	}
	s.setDesktopLyricStyle(true, true, 3)
	if s.desktopLyricAlign != 3 {
		t.Fatalf("交替对齐应保留 3，实际 %d", s.desktopLyricAlign)
	}
	s.setDesktopLyricStyle(true, true, 9)
	if s.desktopLyricAlign != 0 {
		t.Fatalf("越界对齐应收敛到 0，实际 %d", s.desktopLyricAlign)
	}
}

func TestDesktopLyricLookCyclesFiveStyles(t *testing.T) {
	var saved []string
	s := newTestShell(ShellDeps{SaveDesktopLyricLook: func(look string, nextAlways bool) error {
		saved = append(saved, look)
		return nil
	}})
	if s.desktopLyricLook != "glass" {
		t.Fatalf("默认样式应为 glass，实际 %q", s.desktopLyricLook)
	}
	for _, want := range []string{"light", "outline", "color", "plain", "glass"} {
		s.setDesktopLyricLook(want)
		if s.desktopLyricLook != want {
			t.Fatalf("样式应为 %q，实际 %q", want, s.desktopLyricLook)
		}
	}
	if len(saved) != 5 {
		t.Fatalf("应保存五次，实际 %v", saved)
	}
}

func TestLyricToolsFollowScreenMiddle(t *testing.T) {
	cases := []struct {
		name           string
		areaY, areaH   int
		winY, winH     int
		cur, wantUnder bool
	}{
		{"默认底部在上", 0, 1000, 850, 150, false, false},
		{"上半屏翻到下方", 0, 1000, 100, 150, false, true},
		{"中线附近不抖", 0, 1000, 410, 150, false, false},
		{"已在下保持", 0, 1000, 400, 150, true, true},
		{"越线后翻回", 0, 1000, 500, 150, true, false},
	}
	for _, c := range cases {
		got := lyricToolsUnder(c.areaY, c.areaH, c.winY, c.winH, c.cur)
		if got != c.wantUnder {
			t.Fatalf("%s: got under=%v want %v", c.name, got, c.wantUnder)
		}
	}
}

func TestDesktopLyricAlternateAlignment(t *testing.T) {
	for _, c := range []struct {
		idx  int
		want ui.Align
	}{
		{0, ui.Start},
		{1, ui.End},
		{2, ui.Start},
		{3, ui.End},
	} {
		if got := desktopLyricAlignFor(3, c.idx); got != c.want {
			t.Fatalf("交替第 %d 行对齐=%v，期望 %v", c.idx, got, c.want)
		}
	}
	if got := desktopLyricAlignFor(1, 1); got != ui.Start {
		t.Fatalf("左对齐不应随行号变化: %v", got)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestDesktopLyricAlternateAnimatesLineChange(t *testing.T) {
	// 歌词用 ASCII：本测试量字形墨迹的左右边界，与哪种文字无关；CI 的 ubuntu
	// runner 没装中文字体，用中文会一个字形都画不出来（墨迹恒空）。
	fp := &fakePlayer{playing: true, pos: 5 * time.Second, dur: time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "first lyric line"},
		{At: 20 * time.Second, Text: "second lyric line"},
		{At: 40 * time.Second, Text: "third lyric line"},
	}}
	s.desktopLyricSize = 34
	s.desktopLyricNextLine = true
	s.desktopLyricLook = "plain"
	s.desktopLyricAlign = 3
	tt := ui.NewTester(DesktopLyricsView(s), 900, 220)
	band := func(y0, y1 int) (int, int) {
		img := tt.Image()
		minX, maxX := img.Bounds().Dx(), -1
		for y := y0; y < y1; y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				_, _, _, a := img.At(x, y).RGBA()
				if a > 0x2000 {
					if x < minX {
						minX = x
					}
					if x > maxX {
						maxX = x
					}
				}
			}
		}
		return minX, maxX
	}
	tt.Frame()
	startMain, _ := band(60, 126)
	_, startNext := band(140, 185)

	fp.pos = 25 * time.Second
	tt.Frame() // 过渡起点：视觉仍在旧位置
	atStartMain, _ := band(60, 126)
	_, atStartNext := band(140, 185)
	// 起点用测量宽度估算旧位置，允许字形宽度误差；关键是不要瞬跳到终点。
	if absInt(atStartMain-startMain) > 40 || absInt(atStartNext-startNext) > 40 {
		t.Fatalf("过渡起点应接近旧位置: main %d->%d next %d->%d", startMain, atStartMain, startNext, atStartNext)
	}

	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	midMain, _ := band(60, 126)
	_, midNext := band(140, 185)

	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	endMain, _ := band(60, 126)
	_, endNext := band(140, 185)

	if !(midMain > startMain+8 && midMain < endMain-8) {
		t.Fatalf("主行过渡中途应既不在起点也不在终点: start=%d mid=%d end=%d", startMain, midMain, endMain)
	}
	if !(midNext < startNext-8 && midNext > endNext+8) {
		t.Fatalf("副行过渡中途应既不在起点也不在终点: start=%d mid=%d end=%d", startNext, midNext, endNext)
	}
}

func TestDesktopLyricNextRule(t *testing.T) {
	if !desktopLyricShowNext("", "下一句", true, false) {
		t.Fatal("无翻译时应预告下一行")
	}
	if desktopLyricShowNext("译文", "下一句", true, false) {
		t.Fatal("有翻译且未打开开关时应只显示翻译")
	}
	if !desktopLyricShowNext("译文", "下一句", true, true) {
		t.Fatal("有翻译但打开开关时应同时显示下一行")
	}
	if desktopLyricShowNext("", "下一句", false, true) {
		t.Fatal("关闭下一行预览后不应显示")
	}
}

func TestDesktopLyricSecondaryAlignFollowsMainInAlternate(t *testing.T) {
	if got := desktopLyricSecondaryAlign(ui.Start, true); got != ui.End {
		t.Fatalf("交替：主行左，副行应右，实际 %v", got)
	}
	if got := desktopLyricSecondaryAlign(ui.End, true); got != ui.Start {
		t.Fatalf("交替：主行右，副行应左，实际 %v", got)
	}
	if got := desktopLyricSecondaryAlign(ui.Start, false); got != ui.Start {
		t.Fatalf("普通对齐副行应跟随主行，实际 %v", got)
	}
}

func TestDesktopLyricAlignOptionsMatchLabels(t *testing.T) {
	for _, opt := range desktopLyricAlignOptions {
		if got := desktopLyricAlignLabel(opt.value); got != opt.label {
			t.Fatalf("选项 %q 绑定值 %d，但 label 返回 %q", opt.label, opt.value, got)
		}
		if got := desktopLyricAlignFor(opt.value, 0); opt.label == "左" && got != ui.Start {
			t.Fatalf("左对齐落点 %v", got)
		}
	}
}

func TestDesktopLyricAlignmentMovesText(t *testing.T) {
	// 歌词用 ASCII：本测试量字形墨迹的左右边界，与哪种文字无关；CI 的 ubuntu
	// runner 没装中文字体，用中文会一个字形都画不出来（墨迹恒空）。
	fp := &fakePlayer{playing: true, pos: 5 * time.Second, dur: time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{{At: 0, Text: "alignment test"}}}
	s.desktopLyricSize = 34
	s.desktopLyricNextLine = false
	s.desktopLyricLook = "plain"
	tt := ui.NewTester(DesktopLyricsView(s), 900, 160)
	box := func(align int) (int, int) {
		s.desktopLyricAlign = align
		tt.Frame()
		img := tt.Image()
		minX, maxX := img.Bounds().Dx(), -1
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				_, _, _, a := img.At(x, y).RGBA()
				if a > 0x2000 {
					if x < minX {
						minX = x
					}
					if x > maxX {
						maxX = x
					}
				}
			}
		}
		return minX, maxX
	}
	left := 1
	center := 0
	right := 2
	l0, l1 := box(left)
	c0, c1 := box(center)
	r0, r1 := box(right)
	if !(l0 < c0-40 && l1 < c1) {
		t.Fatalf("左对齐左缘应最靠左: left=%d..%d mid=%d..%d", l0, l1, c0, c1)
	}
	if !(r1 > c1+40 && r0 > c0) {
		t.Fatalf("右对齐右缘应最靠右: mid=%d..%d right=%d..%d", c0, c1, r0, r1)
	}
}

func TestDesktopLyricLockedHotspotOnlyAndUnlocks(t *testing.T) {
	var region ui.Rect
	var set, cleared int
	s := newTestShell(ShellDeps{
		SetDesktopLyricLockHotspot: func(x, y, w, h int) {
			region = ui.Rect{X: float32(x), Y: float32(y), W: float32(w), H: float32(h)}
			set++
		},
		ClearDesktopLyricLockHotspot: func() { cleared++ },
	})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{{At: 0, Text: "锁定测试歌词"}}}
	s.desktopLyricLocked = true
	s.desktopLyricLook = "glass"
	tt := ui.NewTester(DesktopLyricsView(s), 900, 300)
	tt.Frame()
	tt.Frame()
	if set == 0 || region.W <= 0 || region.H <= 0 {
		t.Fatalf("锁定后应只报一个小矩形小锁: set=%d rect=%+v", set, region)
	}
	if region.W > 60 || region.H > 60 || region.W >= 900 || region.H >= 300 {
		t.Fatalf("小锁不应是整窗: %+v", region)
	}
	// 新设计：歌词窗内不再画锁标（那层点击穿不过去），可见的小锁是独立小窗，
	// 由它接收点击解锁。
	if tt.HasText("解锁桌面歌词") {
		t.Fatalf("锁定后歌词窗内不应再画小锁标记: %v", tt.Texts())
	}
	hk := ui.NewTester(DesktopLyricLockHotspot(s), 44, 44)
	hk.Frame()
	if err := hk.Click("解锁桌面歌词"); err != nil {
		t.Fatalf("点小锁失败: %v", err)
	}
	hk.Frame()
	if s.desktopLyricLocked {
		t.Fatal("点小锁后应解锁")
	}
	if cleared == 0 {
		t.Fatalf("解锁后应清空小锁窗，cleared=%d", cleared)
	}
}

func TestDesktopLyricGlassAlphaMapping(t *testing.T) {
	// 0=实色(1)，100=可读性下限；随滑杆增大单调变透。
	for _, floor := range []float32{0.55, 0.60, 0.50} {
		if got := desktopLyricGlassAlpha(0, floor); math.Abs(float64(got-1)) > 1e-6 {
			t.Fatalf("opacity 0 floor %v = %v, want 1", floor, got)
		}
		if got := desktopLyricGlassAlpha(100, floor); math.Abs(float64(got-floor)) > 1e-6 {
			t.Fatalf("opacity 100 floor %v = %v, want %v", floor, got, floor)
		}
		if !(desktopLyricGlassAlpha(30, floor) > desktopLyricGlassAlpha(90, floor)) {
			t.Fatalf("floor %v: 透明度应随滑杆增大而变透", floor)
		}
	}
}

func TestDesktopLyricLooksFollowGlassOpacity(t *testing.T) {
	s := newTestShell(ShellDeps{})
	var th ui.Theme
	// 深色胶囊底：滑杆 0 实色、100 最透，中间值介于两者之间。
	s.glassOpacity = 0
	solid := s.desktopLyricLookOf(&th, "glass").pill.A
	s.glassOpacity = 100
	sheer := s.desktopLyricLookOf(&th, "glass").pill.A
	if !(solid > sheer) {
		t.Fatalf("深色胶囊底应随滑杆变透: 0=%v 100=%v", solid, sheer)
	}
	s.glassOpacity = 50
	mid := s.desktopLyricLookOf(&th, "glass").pill.A
	if !(mid < solid && mid > sheer) {
		t.Fatalf("中间值应在两端之间: solid=%v mid=%v sheer=%v", solid, mid, sheer)
	}
	// 浅色胶囊底同样跟随。
	s.glassOpacity = 0
	lightSolid := s.desktopLyricLookOf(&th, "light").pill.A
	s.glassOpacity = 100
	lightSheer := s.desktopLyricLookOf(&th, "light").pill.A
	if !(lightSolid > lightSheer) {
		t.Fatalf("浅色胶囊底应随滑杆变透: 0=%v 100=%v", lightSolid, lightSheer)
	}
	// 描边样式：描边透明度也由滑杆派生。
	for _, id := range []string{"outline", "color"} {
		s.glassOpacity = 0
		full := s.desktopLyricLookOf(&th, id).edge.A
		s.glassOpacity = 100
		faint := s.desktopLyricLookOf(&th, id).edge.A
		if !(full > faint) {
			t.Fatalf("%s 描边应随滑杆变透: 0=%v 100=%v", id, full, faint)
		}
	}
}

func TestLyricWindowSizeAfterDrag(t *testing.T) {
	cases := []struct {
		w, h, dx, dy float32
		wantW, wantH int
	}{
		{900, 200, 100, 50, 1000, 250},
		{100, 100, 0, 0, 360, 100},
		{100, 50, 0, 0, 360, 96},
		{1500, 550, 500, 500, 1600, 600},
	}
	for _, c := range cases {
		w, h := lyricWindowSizeAfterDrag(c.w, c.h, c.dx, c.dy)
		if w != c.wantW || h != c.wantH {
			t.Fatalf("drag %+v => %dx%d, want %dx%d", c, w, h, c.wantW, c.wantH)
		}
	}
}
