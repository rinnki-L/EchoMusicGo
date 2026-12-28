package ui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func miroTestMetrics(text string) []miroGlyphMetric {
	clusters := miroGraphemes(text)
	out := make([]miroGlyphMetric, 0, len(clusters))
	for _, ch := range clusters {
		em := float32(0.55)
		r := []rune(ch)[0]
		switch {
		case r == ' ':
			em = 0.32
		case r > 0x2e80:
			em = 1
		}
		out = append(out, miroGlyphMetric{Ch: ch, Em: em})
	}
	return out
}

func TestMiroFitLineBasics(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		w, h     float32
		wantRows int
		minSize  float32
		maxSize  float32
	}{
		{"normal", "故事的小黄花", 800, 300, 1, 30, miroMaxFont},
		{"long", strings.Repeat("长", 80), 360, 180, 2, miroMinFont, miroMaxFont},
		{"narrowEnglish", "We are the champions my friend", 180, 120, 2, miroMinFont, miroMaxFont},
		{"single", "夜", 400, 120, 1, 20, miroMaxFont},
		{"empty", "", 400, 120, 0, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := miroFitLine(miroTestMetrics(c.text), c.w, c.h, 7)
			if c.wantRows == 0 {
				if len(got.Rows) != 0 || got.Size != 0 {
					t.Fatalf("空文本应返回空布局：%+v", got)
				}
				return
			}
			if len(got.Rows) < c.wantRows {
				t.Fatalf("行数 = %d，期望至少 %d", len(got.Rows), c.wantRows)
			}
			if got.Size < c.minSize || got.Size > c.maxSize {
				t.Fatalf("字号 = %.1f，期望 %.1f..%.1f", got.Size, c.minSize, c.maxSize)
			}
			for i, row := range got.Rows {
				if row.Width > c.w+c.w*0.001 && len(row.Glyphs) > 1 {
					t.Fatalf("第 %d 行宽 %.1f 超出 %.1f", i, row.Width, c.w)
				}
				for j := 1; j < len(row.Glyphs); j++ {
					if row.Glyphs[j].X < row.Glyphs[j-1].X {
						t.Fatalf("第 %d 行字序错乱", i)
					}
				}
			}
		})
	}
}

func TestMiroFitLineLongShrinks(t *testing.T) {
	short := miroFitLine(miroTestMetrics(strings.Repeat("字", 12)), 600, 300, 1)
	long := miroFitLine(miroTestMetrics(strings.Repeat("字", 72)), 600, 300, 1)
	if long.Size >= short.Size {
		t.Fatalf("长句字号应更小：short=%.1f long=%.1f", short.Size, long.Size)
	}
	if len(long.Rows) < 2 {
		t.Fatalf("72 字长句应换行，得 %d 行", len(long.Rows))
	}
}

func TestMiroWrapMetricsSpaces(t *testing.T) {
	metrics := miroTestMetrics("hello brave new world")
	rows := miroWrapMetrics(metrics, 100, 20)
	if len(rows) < 2 {
		t.Fatalf("应换行，得 %d 行", len(rows))
	}
	for i, span := range rows {
		if span[0] >= span[1] {
			t.Fatalf("第 %d 行为空", i)
		}
		if strings.TrimSpace(metrics[span[0]].Ch) == "" {
			t.Fatalf("第 %d 行以空格开头", i)
		}
	}
}

func TestMiroGlyphTimesEstimated(t *testing.T) {
	line := LyricLine{At: 10 * time.Second, Text: "从出生那年就飘着"}
	times := miroGlyphTimes(line, 14*time.Second)
	if len(times) != len([]rune(line.Text)) {
		t.Fatalf("时间数 = %d，期望 %d", len(times), len([]rune(line.Text)))
	}
	for i, gt := range times {
		if gt.Start < 0 || gt.Start >= 4*time.Second {
			t.Fatalf("第 %d 字起始 %v 越界", i, gt.Start)
		}
		if gt.Dur <= 0 {
			t.Fatalf("第 %d 字时长为 0", i)
		}
		if i > 0 && gt.Start < times[i-1].Start {
			t.Fatalf("第 %d 字起始倒序", i)
		}
	}
}

func TestMiroGlyphTimesWords(t *testing.T) {
	line := LyricLine{
		At: 2 * time.Second, Text: "hello world",
		Words: []LyricWord{
			{At: 2 * time.Second, Duration: 400 * time.Millisecond, Text: "hello"},
			{At: 2600 * time.Millisecond, Duration: 500 * time.Millisecond, Text: " world"},
		},
	}
	times := miroGlyphTimes(line, 5*time.Second)
	if len(times) != 11 {
		t.Fatalf("时间数 = %d，期望 11", len(times))
	}
	if times[0].Start != 0 {
		t.Fatalf("hello 起点 = %v，期望 0", times[0].Start)
	}
	if times[6].Start != 600*time.Millisecond {
		t.Fatalf("world 起点 = %v，期望 600ms", times[6].Start)
	}
}

func TestMiroGlyphTimesLongTail(t *testing.T) {
	// 末句后面到曲终很久：字应仍在几秒内写完，而不是摊到整首。
	times := miroGlyphTimes(LyricLine{At: 10 * time.Second, Text: "童年的荡秋千"}, 180*time.Second)
	if len(times) == 0 {
		t.Fatal("无时间")
	}
	for i, gt := range times {
		if gt.Start > 7*time.Second {
			t.Fatalf("第 %d 字起笔 %v 超过书写窗", i, gt.Start)
		}
	}
}

func TestMiroPageMotion(t *testing.T) {
	page := miroPageFor(10*time.Second, 14*time.Second)
	if opacity, _, _ := miroPageMotion(page, 9*time.Second, false); opacity != 0 {
		t.Fatalf("开始前透明度 = %v，期望 0", opacity)
	}
	opacity, lift, zoom := miroPageMotion(page, 11*time.Second, false)
	if opacity < 0.9 {
		t.Fatalf("句中透明度 = %v，期望接近 1", opacity)
	}
	if lift != 0 {
		t.Fatalf("句中上浮 = %v，期望 0", lift)
	}
	if zoom < 0.94 || zoom > 1.04 {
		t.Fatalf("缩放 = %v 越界", zoom)
	}
	if _, _, stillZoom := miroPageMotion(page, 11*time.Second, true); stillZoom != 1 {
		t.Fatalf("减少动态时缩放 = %v，期望 1", stillZoom)
	}
	if opacity, _, _ := miroPageMotion(page, 14*time.Second, false); opacity != 0 {
		t.Fatalf("结束后透明度 = %v，期望 0", opacity)
	}
}

func TestMiroContextLines(t *testing.T) {
	lines := []LyricLine{
		{Text: "第一句"},
		{Text: "  "},
		{Text: "第三句"},
		{Text: "第四句"},
		{Text: ""},
		{Text: "第六句"},
	}
	prev, next := miroContextLines(lines, 2, 2)
	if len(prev) != 1 || prev[0].Text != "第一句" {
		t.Fatalf("前文 = %+v，期望只取第一句", prev)
	}
	if len(next) != 2 || next[0].Text != "第四句" || next[1].Text != "第六句" {
		t.Fatalf("后文 = %+v，期望跳过空行", next)
	}
	if p, n := miroContextDepth(500, 400); p != 1 || n != 1 {
		t.Fatalf("窄窗上下文 = %d/%d，期望 1/1", p, n)
	}
	if p, n := miroContextDepth(905, 438); p != 1 || n != 1 {
		t.Fatalf("1100×720 上下文 = %d/%d，期望 1/1", p, n)
	}
	if p, n := miroContextDepth(500, 250); p != 0 || n != 0 {
		t.Fatalf("极窄上下文 = %d/%d，期望 0/0", p, n)
	}
	if p, n := miroContextDepth(900, 600); p != 2 || n != 2 {
		t.Fatalf("宽窗上下文 = %d/%d，期望 2/2", p, n)
	}
}

func TestMiroGraphemes(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"e\u0301a", 2}, // e + combining acute 是一个字素
		{"你\u0301好", 2}, // 组合记号跟随基字符
		{"👨\u200d👩\u200d👧", 1},
		{"👍\U0001f3fb", 1}, // 肤色修饰符跟随
	}
	for _, c := range cases {
		if got := len(miroGraphemes(c.in)); got != c.want {
			t.Fatalf("miroGraphemes(%q) = %d，期望 %d", c.in, got, c.want)
		}
	}
	for _, gt := range miroGlyphTimes(LyricLine{At: 0, Text: "e\u0301a"}, 4*time.Second) {
		if gt.Dur <= 0 {
			t.Fatalf("字素时间无时长：%+v", gt)
		}
	}
	if got := len(miroGlyphTimes(LyricLine{At: 0, Text: "e\u0301a"}, 4*time.Second)); got != 2 {
		t.Fatalf("组合字素时间数 = %d，期望 2", got)
	}
}

func TestMiroDisplayTextAndPauseBoundary(t *testing.T) {
	if got := miroDisplayText(LyricLine{}); got != "♪" {
		t.Fatalf("空白行占位 = %q，期望 ♪", got)
	}
	if got := miroDisplayText(LyricLine{Translation: "translation"}); got != "" {
		t.Fatalf("有译文时不应加 ♪，得 %q", got)
	}
	if got := miroPausedOpacity(0); got < 0.3 {
		t.Fatalf("暂停句首透明度 = %v，期望可读下限", got)
	}
	if got := miroPausedOpacity(0.9); got != 0.9 {
		t.Fatalf("正常透明度被改：%v", got)
	}
}

func TestMiroContentBudget(t *testing.T) {
	for _, h := range []float32{300, 438, 600, 900} {
		current, trans, rom := miroContentBudget(h)
		if current <= 0 || trans <= 0 || rom <= 0 {
			t.Fatalf("h=%.0f 预算非正：%.1f/%.1f/%.1f", h, current, trans, rom)
		}
		if current > h*0.41 || trans > 60 || rom > 32 {
			t.Fatalf("h=%.0f 预算越界：%.1f/%.1f/%.1f", h, current, trans, rom)
		}
	}
}

func TestMiroPaletteUsesTheme(t *testing.T) {
	dark := ui.DarkTheme()
	shade := paletteFor(true).cardShade
	pal := miroPaletteFor(dark, ui.Hex("#e5484d"), shade)
	if pal.ink != dark.Text || pal.muted != dark.TextMuted {
		t.Fatalf("字色未跟随主题：ink=%v muted=%v", pal.ink, pal.muted)
	}
	if pal.border != dark.Border {
		t.Fatalf("边框色 = %v，期望主题 Border %v", pal.border, dark.Border)
	}
	if pal.shadow != shade {
		t.Fatalf("阴影色 = %v，期望主题 cardShade %v", pal.shadow, shade)
	}
	if pal.paper.A == 0 || pal.wave.A == 0 || pal.grain.A == 0 {
		t.Fatalf("纸面色透明：%+v", pal)
	}
	if pal.paper == pal.edge {
		t.Fatalf("纸面中心与边缘应不同")
	}
}

func TestMiroAlphaStepQuantized(t *testing.T) {
	for _, a := range []float32{0, 0.01, 0.2, 0.333, 0.999, 1} {
		got := miroAlphaStep(a)
		if got < 0 || got > 1 {
			t.Fatalf("alpha %.3f -> %.3f 越界", a, got)
		}
		if got < 0.999 && math.Abs(float64(got*24)-math.Round(float64(got*24))) > 1e-4 {
			t.Fatalf("alpha %.3f -> %.3f 未量化", a, got)
		}
	}
}

func TestMiroRuneJitterRange(t *testing.T) {
	for i := 0; i < 100; i++ {
		dy, angle := miroRuneJitter(42, i)
		if dy < -0.06 || dy > 0.06 {
			t.Fatalf("第 %d 字错落 %v 越界", i, dy)
		}
		if angle < -2.4 || angle > 2.4 {
			t.Fatalf("第 %d 字旋转 %v 越界", i, angle)
		}
	}
}
