package ui

// 心象（Cadenza）纯布局单测：落点必须不越界、不重叠；窄窗纵向堆叠，
// 前句在上一句之下、后句在当前句之下；字号随宽度/字数单调收敛。

import (
	"strings"
	"testing"
	"time"
)

func cadenzaVisibleSpots(hero cadenzaSpot, frags []cadenzaSpot) []cadenzaSpot {
	out := make([]cadenzaSpot, 0, len(frags)+1)
	if hero.Visible {
		out = append(out, hero)
	}
	for _, f := range frags {
		if f.Visible {
			out = append(out, f)
		}
	}
	return out
}

func cadenzaAssertInsideAndApart(t *testing.T, hero cadenzaSpot, spots []cadenzaSpot, pad, w, h float32) {
	t.Helper()
	all := cadenzaVisibleSpots(hero, spots)
	for i, s := range all {
		if !cadenzaInside(s, pad, w, h) {
			t.Fatalf("第 %d 块越界：spot=%+v bounds=%+v area=(%v,%v) pad=%v", i, s, cadenzaRotatedBounds(s), w, h, pad)
		}
	}
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if cadenzaOverlaps(all[i], all[j], 0) {
				t.Fatalf("第 %d 与第 %d 块重叠：%+v / %+v", i, j, all[i], all[j])
			}
		}
	}
}

func TestCadenzaScatterWide(t *testing.T) {
	cases := []struct {
		name    string
		w, h    float32
		hero    cadenzaSize
		frags   []cadenzaSize
		prev    int
		minSeen int
	}{
		{
			name: "normal", w: 800, h: 460,
			hero:  cadenzaSize{W: 520, H: 170},
			frags: []cadenzaSize{{210, 56}, {180, 52}, {220, 60}, {190, 54}},
			prev:  2, minSeen: 4,
		},
		{
			name: "long hero", w: 900, h: 460,
			hero:  cadenzaSize{W: 700, H: 260},
			frags: []cadenzaSize{{200, 56}, {180, 52}, {210, 58}},
			prev:  1, minSeen: 2,
		},
		{
			name: "many fragments", w: 1000, h: 500,
			hero: cadenzaSize{W: 480, H: 160},
			frags: []cadenzaSize{
				{180, 52}, {200, 56}, {160, 50}, {210, 60},
				{190, 54}, {170, 52}, {200, 58},
			},
			prev: 3, minSeen: 5,
		},
		{
			name: "wide translation hero", w: 760, h: 420,
			hero:  cadenzaSize{W: 460, H: 220},
			frags: []cadenzaSize{{220, 60}, {200, 56}},
			prev:  1, minSeen: 2,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hero, spots := cadenzaScatter(cadenzaScatterInput{
				W: tc.w, H: tc.h, Hero: tc.hero, Frags: tc.frags, PrevCount: tc.prev, Seed: 7.25,
			})
			cadenzaAssertInsideAndApart(t, hero, spots, 24, tc.w, tc.h)
			seen := 0
			for _, s := range spots {
				if s.Visible {
					seen++
				}
			}
			if seen < tc.minSeen {
				t.Fatalf("可见碎片 %d（期望至少 %d），spots=%+v", seen, tc.minSeen, spots)
			}
		})
	}
}

func TestCadenzaScatterNarrowStacks(t *testing.T) {
	cases := []struct {
		name string
		w, h float32
		hero cadenzaSize
		fr   []cadenzaSize
		prev int
	}{
		{"phone", 420, 520, cadenzaSize{W: 360, H: 150}, []cadenzaSize{{300, 54}, {260, 50}, {300, 56}, {260, 52}}, 2},
		{"short", 360, 420, cadenzaSize{W: 300, H: 120}, []cadenzaSize{{240, 50}, {220, 48}}, 1},
		{"tall hero leaves no room", 380, 420, cadenzaSize{W: 340, H: 300}, []cadenzaSize{{240, 50}, {220, 48}}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hero, spots := cadenzaScatter(cadenzaScatterInput{
				W: tc.w, H: tc.h, Hero: tc.hero, Frags: tc.fr, PrevCount: tc.prev, Seed: 3.5, Narrow: true,
			})
			cadenzaAssertInsideAndApart(t, hero, spots, cadenzaScatterPad(true, tc.h), tc.w, tc.h)
			if hero.Rotate != 0 {
				t.Fatalf("窄窗当前句不应旋转：%v", hero.Rotate)
			}
			for i, s := range spots {
				if !s.Visible {
					continue
				}
				if s.Rotate != 0 {
					t.Fatalf("窄窗碎片不应旋转：%+v", s)
				}
				if i < tc.prev && s.Y+s.H > hero.Y+0.01 {
					t.Fatalf("前句块 %d 应在当前句上方：spot=%+v hero=%+v", i, s, hero)
				}
				if i >= tc.prev && s.Y < hero.Y+hero.H-0.01 {
					t.Fatalf("后句块 %d 应在当前句下方：spot=%+v hero=%+v", i, s, hero)
				}
			}
		})
	}
}

func TestCadenzaScatterMinimumWindow(t *testing.T) {
	// 640×480 / 720×480 的歌词区：w-2*28, h-96-54-104。
	cases := []struct {
		name string
		w, h float32
		hero cadenzaSize
		fr   []cadenzaSize
		prev int
	}{
		{"640x480", 584, 226, cadenzaSize{W: 360, H: 92}, []cadenzaSize{{190, 34}, {190, 34}}, 1},
		{"720x480", 664, 226, cadenzaSize{W: 420, H: 92}, []cadenzaSize{{200, 34}, {200, 34}}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hero, spots := cadenzaScatter(cadenzaScatterInput{
				W: tc.w, H: tc.h, Hero: tc.hero, Frags: tc.fr, PrevCount: tc.prev, Seed: 4.2, Narrow: true,
			})
			cadenzaAssertInsideAndApart(t, hero, spots, cadenzaScatterPad(true, tc.h), tc.w, tc.h)
			if !cadenzaAnyVisible(spots) {
				t.Fatalf("最低窗口下至少应有一块上下文碎片可见：hero=%+v spots=%+v", hero, spots)
			}
		})
	}
}

func TestCadenzaHaloCenterWindowOffset(t *testing.T) {
	// body 在窗口里从 y=96 开始；装饰盒绝对 y = 96+54=150。
	hero := cadenzaSpot{X: 40 + 100, Y: 54 + 80, W: 200, H: 100, Visible: true}
	hx, hy := cadenzaHaloCenter(40, 96+54, 40, 54, hero)
	if abs32f(hx-240) > 0.01 || abs32f(hy-276) > 0.01 {
		t.Fatalf("光圈中心=(%v,%v)，期望 (240,276)", hx, hy)
	}
	// 直接拿 body 相对 spot 会少 96px，这里钉住修复前的错误坐标确实不同。
	if old := hero.Y + hero.H*0.46; abs32f(hy-old) < 90 {
		t.Fatalf("光圈中心没有计入 body 偏移：new=%v old=%v", hy, old)
	}
}

func TestCadenzaEntryProgress(t *testing.T) {
	cases := []struct {
		name    string
		since   float64
		still   bool
		playing bool
		want    float32
	}{
		{"playing start", 0, false, true, 0},
		{"playing mid", 0.3, false, true, 0.75},
		{"playing settled", 0.6, false, true, 1},
		{"paused mid", 0.1, false, false, 1},
		{"motion off", 0.1, true, true, 1},
		{"prelude", -1, false, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cadenzaEntryProgress(tc.since, tc.still, tc.playing); abs32f(got-tc.want) > 0.001 {
				t.Fatalf("cadenzaEntryProgress(%v,%v,%v)=%v，期望 %v", tc.since, tc.still, tc.playing, got, tc.want)
			}
		})
	}
}

func TestCadenzaWordsHash(t *testing.T) {
	a := []LyricWord{{At: 0, Duration: time.Second, Text: "逐字"}}
	b := []LyricWord{{At: 0, Duration: time.Second, Text: "逐字"}}
	c := []LyricWord{{At: 10 * time.Millisecond, Duration: time.Second, Text: "逐字"}}
	if cadenzaWordsHash(a) != cadenzaWordsHash(b) {
		t.Fatal("相同逐字片段应得到相同 hash")
	}
	if cadenzaWordsHash(a) == cadenzaWordsHash(c) {
		t.Fatal("逐字时间变化应改变 hash")
	}
}

func TestCadenzaScatterDeterministic(t *testing.T) {
	in := cadenzaScatterInput{
		W: 820, H: 480, Hero: cadenzaSize{W: 500, H: 180},
		Frags: []cadenzaSize{{200, 54}, {180, 50}, {210, 56}}, PrevCount: 1, Seed: 42.5,
	}
	h1, s1 := cadenzaScatter(in)
	h2, s2 := cadenzaScatter(in)
	if h1 != h2 || len(s1) != len(s2) {
		t.Fatalf("同输入应得到同布局：%+v/%+v vs %+v/%+v", h1, s1, h2, s2)
	}
	for i := range s1 {
		if s1[i] != s2[i] {
			t.Fatalf("第 %d 块不确定：%+v vs %+v", i, s1[i], s2[i])
		}
	}
}

func TestCadenzaHeroFont(t *testing.T) {
	cases := []struct {
		name  string
		w     float32
		text  string
		min   float32
		max   float32
		exact float32
	}{
		{name: "wide short", w: 1100, text: "故事的小黄花", min: 53, max: 54},
		{name: "wide long", w: 1100, text: strings.Repeat("长", 30), min: 30, max: 40},
		{name: "narrow long", w: 300, text: strings.Repeat("长", 30), min: 20, max: 21, exact: 20},
		{name: "medium", w: 600, text: "一二三四五六七八九十十一十二", min: 33, max: 38},
		{name: "empty text", w: 800, text: "", min: 49, max: 54},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := cadenzaHeroFont(tc.w, tc.text)
			if got < tc.min || got > tc.max {
				t.Fatalf("cadenzaHeroFont(%v,%q)=%v 超出 [%v,%v]", tc.w, tc.text, got, tc.min, tc.max)
			}
			if tc.exact != 0 && got != tc.exact {
				t.Fatalf("cadenzaHeroFont(%v,%q)=%v，期望 %v", tc.w, tc.text, got, tc.exact)
			}
		})
	}
}

func TestCadenzaSplitPhrase(t *testing.T) {
	longCN := "第一段歌词写到这里应该断开，第二段歌词继续写下去再把画面填满"
	cases := []struct {
		name     string
		text     string
		maxRunes int
		want     []string
	}{
		{name: "empty", text: "   ", maxRunes: 20},
		{name: "short", text: "短句", maxRunes: 20, want: []string{"短句"}},
		{
			name: "chinese punctuation", text: longCN, maxRunes: 20,
			want: []string{"第一段歌词写到这里应该断开，", "第二段歌词继续写下去再把画面填满"},
		},
		{
			name: "english words", text: "we were dancing under the streetlight and the city kept spinning around", maxRunes: 24,
			want: []string{"we were dancing under t…", "and the city kept spinn…"},
		},
		{name: "no break long", text: strings.Repeat("字", 30), maxRunes: 12, want: []string{"字字字字字字字字字字字…", "字字字字字字字字字字字…"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := cadenzaSplitPhrase(tc.text, tc.maxRunes)
			if len(got) != len(tc.want) {
				t.Fatalf("cadenzaSplitPhrase(%q)=%q，期望 %q", tc.text, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("第 %d 段=%q，期望 %q（整组 %q）", i, got[i], tc.want[i], got)
				}
			}
			for i, part := range got {
				if n := len([]rune(part)); n > tc.maxRunes {
					t.Fatalf("第 %d 段 %q 长度 %d 超过 %d", i, part, n, tc.maxRunes)
				}
			}
		})
	}
}

func TestCadenzaRotatedBounds(t *testing.T) {
	b := cadenzaRotatedBounds(cadenzaSpot{X: 0, Y: 0, W: 100, H: 50, Rotate: 90})
	if abs32f(b.W-50) > 0.01 || abs32f(b.H-100) > 0.01 {
		t.Fatalf("90° 旋转后包围盒 = %+v，期望 50×100", b)
	}
	if abs32f(b.X-25) > 0.01 || abs32f(b.Y+25) > 0.01 {
		t.Fatalf("旋转中心应保持不变：%+v", b)
	}
}

func abs32f(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
