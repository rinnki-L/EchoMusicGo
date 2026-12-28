package ui

import (
	"math"
	"strings"
	"testing"
	"time"
)

// fumeTestMeasure 是确定性的文字测量器：中文 1em、ASCII 0.55em、空格
// 0.32em，按宽度贪心换行，行高 1.32。生产路径换成 MyGo Context.MeasureText。
func fumeTestMeasure(text string, size, width float32, _ int) float32 {
	if strings.TrimSpace(text) == "" {
		return 0
	}
	rows := 1
	lineW := float32(0)
	for _, r := range text {
		adv := size * 0.55
		switch {
		case r == ' ':
			adv = size * 0.32
		case r >= 0x2e80:
			adv = size
		}
		if lineW+adv > width && lineW > 0 {
			rows++
			lineW = 0
		}
		lineW += adv
	}
	return float32(rows) * size * 1.32
}

func fumeTestLines(n int) []LyricLine {
	texts := []string{
		"故事的小黄花", "从出生那年就飘着", "童年的荡秋千", "随记忆一直晃到现在",
		"吹着前奏望着天空", "我想起花瓣试着掉落", "为你翘课的那一天", "花落的那一天",
		"教室的那一间", "我怎么看不见", "消失的下雨天", "我好想再淋一遍",
	}
	out := make([]LyricLine, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, LyricLine{At: time.Duration(i) * 5 * time.Second, Text: texts[i%len(texts)]})
	}
	return out
}

func TestFumeBuildArticleBasics(t *testing.T) {
	cases := []struct {
		name       string
		lines      []LyricLine
		w, h       float32
		wantBlocks int
		minColumns int
	}{
		{"normal", fumeTestLines(8), 1200, 624, 8, 2},
		{"empty", nil, 1200, 624, 0, 0},
		{"blankLines", []LyricLine{{At: 0, Text: "  "}, {At: time.Second, Text: ""}}, 900, 600, 0, 0},
		{"narrow", fumeTestLines(6), 480, 700, 6, 1},
		{"wideLong", fumeTestLines(30), 1600, 900, 30, 3},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			a := fumeBuildArticle(c.lines, c.w, c.h, fumeTestMeasure, "test")
			if len(a.Blocks) != c.wantBlocks {
				t.Fatalf("块数 = %d，期望 %d", len(a.Blocks), c.wantBlocks)
			}
			if c.wantBlocks == 0 {
				if a.Width <= 0 || a.Height <= 0 {
					t.Fatalf("空文章尺寸应为正：%+v", a)
				}
				return
			}
			if a.Columns < c.minColumns {
				t.Fatalf("栏数 = %d，期望至少 %d", a.Columns, c.minColumns)
			}
			if a.Width <= a.Paper.Right-a.Paper.Left || a.Height <= 0 {
				t.Fatalf("文章尺寸不成立：W=%.1f H=%.1f paper=%+v", a.Width, a.Height, a.Paper)
			}
			for i := range a.Blocks {
				b := &a.Blocks[i]
				if b.Font < fumeBodyMinFont || b.Font > fumeHeroMaxFont {
					t.Fatalf("第 %d 块字号 %.1f 越界", i, b.Font)
				}
				if b.W <= 0 || b.H <= 0 || b.TextH <= 0 {
					t.Fatalf("第 %d 块尺寸不成立：%+v", i, b)
				}
				if b.X < a.Paper.Left-0.6 || b.X+b.W > a.Paper.Right+0.6 {
					t.Fatalf("第 %d 块横向越界：x=%.1f w=%.1f paper=%+v", i, b.X, b.W, a.Paper)
				}
				if b.Y < a.Paper.Top-0.6 || b.Y+b.H > a.Paper.Bottom+0.6 {
					t.Fatalf("第 %d 块纵向越界：y=%.1f h=%.1f paper=%+v", i, b.Y, b.H, a.Paper)
				}
				if j, ok := a.BySource[b.Source]; !ok || j != i {
					t.Fatalf("第 %d 块 source=%d 的映射错误：%d/%v", i, b.Source, j, ok)
				}
			}
			// 同一栏内的块不能重叠（hero 跨栏时按覆盖栏处理）。
			for i := 0; i < len(a.Blocks); i++ {
				for j := i + 1; j < len(a.Blocks); j++ {
					if fumeRectOverlap(a.Blocks[i], a.Blocks[j]) {
						t.Fatalf("块 %d 与 %d 重叠：%+v / %+v", i, j, a.Blocks[i], a.Blocks[j])
					}
				}
			}
		})
	}
}

func fumeRectOverlap(a, b fumeBlock) bool {
	const eps = 0.5
	return a.X < b.X+b.W-eps && b.X < a.X+a.W-eps &&
		a.Y < b.Y+b.H-eps && b.Y < a.Y+a.H-eps
}

func TestFumeLongLineWraps(t *testing.T) {
	long := strings.Repeat("这是一句很长的歌词用来验证自动换行和字号收缩", 5)
	a := fumeBuildArticle([]LyricLine{{At: 0, Text: long}}, 900, 700, fumeTestMeasure, "long")
	if len(a.Blocks) != 1 {
		t.Fatalf("块数 = %d", len(a.Blocks))
	}
	b := a.Blocks[0]
	if b.Font < fumeBodyMinFont || b.Font > fumeHeroMaxFont {
		t.Fatalf("长句字号 = %.1f，应收缩到可读区间", b.Font)
	}
	if b.TextH <= b.Font*1.5 {
		t.Fatalf("长句应换行：TextH=%.1f Font=%.1f", b.TextH, b.Font)
	}
	if b.TextW > b.W {
		t.Fatalf("文本宽 %.1f 超过块宽 %.1f", b.TextW, b.W)
	}
}

func TestFumeTranslationReservesHeight(t *testing.T) {
	plain := []LyricLine{{At: 0, Text: "夜空中最亮的星"}}
	withTrans := []LyricLine{{At: 0, Text: "夜空中最亮的星", Translation: "The brightest star in the night sky"}}
	a1 := fumeBuildArticle(plain, 900, 700, fumeTestMeasure, "t")
	a2 := fumeBuildArticle(withTrans, 900, 700, fumeTestMeasure, "t")
	if a2.Blocks[0].H <= a1.Blocks[0].H {
		t.Fatalf("有译文块应更高：%.1f vs %.1f", a2.Blocks[0].H, a1.Blocks[0].H)
	}
	if a2.Blocks[0].TransH <= 0 || a2.Blocks[0].TransFont < CaptionSize {
		t.Fatalf("译文测量未保留：%+v", a2.Blocks[0])
	}
}

func TestFumeNarrowStacksVertically(t *testing.T) {
	a := fumeBuildArticle(fumeTestLines(6), 480, 720, fumeTestMeasure, "narrow")
	if a.Columns != 1 {
		t.Fatalf("窄窗应为单栏，得 %d", a.Columns)
	}
	sorted := make([]fumeBlock, len(a.Blocks))
	copy(sorted, a.Blocks)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j].Y < sorted[i].Y {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Y < sorted[i-1].Y+sorted[i-1].H-0.5 {
			t.Fatalf("纵向堆叠重叠：%.1f+%.1f > %.1f", sorted[i-1].Y, sorted[i-1].H, sorted[i].Y)
		}
	}
}

func TestFumeMixedTextNoOverflow(t *testing.T) {
	a := fumeBuildArticle([]LyricLine{{
		At: 0, Text: "We are the champions 我们一起唱到天亮 and we keep on singing",
	}}, 760, 620, fumeTestMeasure, "mixed")
	b := a.Blocks[0]
	if b.TextW > b.W-b.PadX*2+0.5 {
		t.Fatalf("中英混排文本宽 %.1f 超出内宽 %.1f", b.TextW, b.W-b.PadX*2)
	}
	if b.TextH <= b.Font*1.5 {
		t.Fatalf("中英混排长句应换行：TextH=%.1f Font=%.1f", b.TextH, b.Font)
	}
}

func TestFumeArticleDeterministic(t *testing.T) {
	lines := fumeTestLines(12)
	a := fumeBuildArticle(lines, 1200, 700, fumeTestMeasure, "same")
	b := fumeBuildArticle(lines, 1200, 700, fumeTestMeasure, "same")
	if len(a.Blocks) != len(b.Blocks) {
		t.Fatalf("块数不一致")
	}
	for i := range a.Blocks {
		if a.Blocks[i].X != b.Blocks[i].X || a.Blocks[i].Y != b.Blocks[i].Y ||
			a.Blocks[i].Font != b.Blocks[i].Font {
			t.Fatalf("第 %d 块不确定：%+v vs %+v", i, a.Blocks[i], b.Blocks[i])
		}
	}
	other := fumeBuildArticle(lines, 1200, 700, fumeTestMeasure, "other")
	same := true
	for i := range a.Blocks {
		ob := other.Blocks[other.BySource[a.Blocks[i].Source]]
		if a.Blocks[i].X != ob.X || a.Blocks[i].Y != ob.Y {
			same = false
			break
		}
	}
	if same {
		t.Fatal("不同种子应得到不同错落")
	}
}

func TestFumeHeroFallback(t *testing.T) {
	lines := fumeTestLines(9)
	a := fumeBuildArticle(lines, 1200, 700, fumeTestMeasure, "hero")
	heroes := 0
	for _, b := range a.Blocks {
		if b.Hero {
			heroes++
		}
	}
	if heroes == 0 {
		t.Fatal("没有自然 hero 时应补一块")
	}
}

func TestFumeCameraTarget(t *testing.T) {
	a := fumeBuildArticle(fumeTestLines(10), 1200, 700, fumeTestMeasure, "cam")
	target := fumeCameraTargetFor(&a, 4, 20*time.Second, 1200, 700)
	if target.Scale < 0.5 || target.Scale > 1.9 {
		t.Fatalf("镜头缩放 %.2f 越界", target.Scale)
	}
	bi := a.BySource[4]
	b := a.Blocks[bi]
	if target.X < b.X-0.5 || target.X > b.X+b.W+0.5 {
		t.Fatalf("镜头 X %.1f 不在块内 [%.1f, %.1f]", target.X, b.X, b.X+b.W)
	}
	if target.Y < b.Y-0.5 || target.Y > b.Y+b.H+0.5 {
		t.Fatalf("镜头 Y %.1f 不在块内 [%.1f, %.1f]", target.Y, b.Y, b.Y+b.H)
	}
	if target.X < 0 || target.X > a.Width || target.Y < 0 || target.Y > a.Height {
		t.Fatalf("镜头出文章：%+v article %.0fx%.0f", target, a.Width, a.Height)
	}
}

func TestFumeLineProgress(t *testing.T) {
	line := LyricLine{
		At: 10 * time.Second, Text: "hello world",
		Words: []LyricWord{
			{At: 10 * time.Second, Duration: 400 * time.Millisecond, Text: "hello"},
			{At: 11 * time.Second, Duration: 500 * time.Millisecond, Text: " world"},
		},
	}
	b := fumeBlock{Line: line, Next: 14 * time.Second}
	if got := fumeLineProgress(&b, 9*time.Second); got != 0 {
		t.Fatalf("开唱前 = %v", got)
	}
	if got := fumeLineProgress(&b, 10500*time.Millisecond); got <= 0 || got >= 1 {
		t.Fatalf("第一个词后应在 0..1 之间，得 %v", got)
	}
	if got := fumeLineProgress(&b, 12*time.Second); got != 1 {
		t.Fatalf("唱完 = %v，期望 1", got)
	}
	plain := fumeBlock{Line: LyricLine{At: 0, Text: "无逐字"}, Next: 4 * time.Second}
	if got := fumeLineProgress(&plain, 2*time.Second); got != 0.5 {
		t.Fatalf("整行进度 = %v，期望 0.5", got)
	}
}

func TestFumeCameraStepSettles(t *testing.T) {
	st := fumeCameraState{}
	target := fumeCameraTarget{X: 100, Y: 200, Scale: 1.5}
	if fumeStepCamera(&st, target, 1.0/60, true) {
		t.Fatal("still 首帧只落位，不应继续动画")
	}
	if st.X != 100 || st.Y != 200 || st.Scale != 1.5 {
		t.Fatalf("still 未直接落位：%+v", st)
	}
	st = fumeCameraState{}
	for i := 0; i < 300; i++ {
		fumeStepCamera(&st, target, 1.0/60, false)
	}
	if math.Abs(float64(st.X-target.X)) > 0.5 || math.Abs(float64(st.Y-target.Y)) > 0.5 {
		t.Fatalf("镜头未收敛：%+v -> %+v", st, target)
	}
}

func TestFumeBackdropDeterministic(t *testing.T) {
	paper := fumePaper{Left: 300, Top: 220, Right: 1800, Bottom: 1600}
	a := fumeBuildBackdrop(2400, 1900, paper, "song")
	b := fumeBuildBackdrop(2400, 1900, paper, "song")
	if len(a.Shapes) != 18 || len(b.Shapes) != 18 {
		t.Fatalf("背景形状数 = %d/%d", len(a.Shapes), len(b.Shapes))
	}
	for i := range a.Shapes {
		if a.Shapes[i] != b.Shapes[i] {
			t.Fatalf("第 %d 个形状不确定：%+v vs %+v", i, a.Shapes[i], b.Shapes[i])
		}
		sh := a.Shapes[i]
		if sh.X < 0 || sh.X > 2400 || sh.Y < 0 || sh.Y > 1900 {
			t.Fatalf("第 %d 个形状出界：%+v", i, sh)
		}
		if sh.Size <= 0 || sh.Opacity <= 0 || sh.Opacity > 0.25 {
			t.Fatalf("第 %d 个形状参数越界：%+v", i, sh)
		}
	}
}

func TestFumeHitTest(t *testing.T) {
	a := fumeBuildArticle(fumeTestLines(8), 1200, 700, fumeTestMeasure, "hit")
	target := fumeCameraTargetFor(&a, 3, 15*time.Second, 1200, 700)
	hit := fumeHitTest(&a, target, 3, 1200, 700, 600, 350)
	if hit != 3 {
		t.Fatalf("视口中心命中 source=%d，期望 3", hit)
	}
	if got := fumeHitTest(&a, target, 3, 1200, 700, -50, -50); got != -1 {
		t.Fatalf("视口外应未命中，得 %d", got)
	}
}

func TestFumeActiveExtraFitsViewport(t *testing.T) {
	cases := []struct {
		name string
		w, h float32
	}{
		{"wide", 1100, 624},
		{"narrow", 520, 624},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			a := fumeBuildArticle(fumeTestLines(16), c.w, c.h, fumeTestMeasure, "fit")
			for _, source := range []int{0, 3, 7, 11, 15} {
				cam := fumeCameraTargetFor(&a, source, 0, c.w, c.h)
				bi := fumeNearestBlock(&a, source)
				b := &a.Blocks[bi]
				extra := fumeActiveBlockExtra(b, cam, c.w, c.h)
				if extra < 1 {
					t.Fatalf("source=%d extra=%.2f 小于 1", source, extra)
				}
				cx := c.w/2 + (b.X+b.W/2-cam.X)*cam.Scale
				cy := c.h/2 + (b.Y+b.H/2-cam.Y)*cam.Scale
				halfW := b.W * cam.Scale * extra / 2
				halfH := b.H * cam.Scale * extra / 2
				if cx-halfW < -0.5 || cx+halfW > c.w+0.5 {
					t.Fatalf("source=%d 当前卡片横向越界：cx=%.1f half=%.1f view=%.1f", source, cx, halfW, c.w)
				}
				if cy-halfH < -0.5 || cy+halfH > c.h+0.5 {
					t.Fatalf("source=%d 当前卡片纵向越界：cy=%.1f half=%.1f view=%.1f", source, cy, halfH, c.h)
				}
				// 镜头本身也要保证未放大的当前块完整可见。
				bw := b.W * cam.Scale / 2
				bh := b.H * cam.Scale / 2
				if cx-bw < -0.5 || cx+bw > c.w+0.5 || cy-bh < -0.5 || cy+bh > c.h+0.5 {
					t.Fatalf("source=%d 当前块本体越界：cx=%.1f bw=%.1f cy=%.1f bh=%.1f", source, cx, bw, cy, bh)
				}
			}
		})
	}
}

func TestFumeHitTestActiveExtra(t *testing.T) {
	a := fumeBuildArticle(fumeTestLines(16), 1100, 624, fumeTestMeasure, "active-hit")
	source := 5
	cam := fumeCameraTargetFor(&a, source, 0, 1100, 624)
	b := &a.Blocks[a.BySource[source]]
	extra := fumeActiveBlockExtra(b, cam, 1100, 624)
	if extra <= 1.05 {
		t.Skipf("该源块没有放大空间：extra=%.2f", extra)
	}
	// 正常块右边缘外、抽卡放大后的右边缘内。
	wx := b.X + b.W/2 + b.W*0.52
	wy := b.Y + b.H/2
	sx := float32(550) + (wx-cam.X)*cam.Scale
	sy := float32(312) + (wy-cam.Y)*cam.Scale
	if got := fumeHitTest(&a, cam, source, 1100, 624, sx, sy); got != source {
		t.Fatalf("点击当前卡片放大区域命中=%d，期望 %d", got, source)
	}
}

func TestFumeArticleLineCap(t *testing.T) {
	lines := make([]LyricLine, 0, 700)
	for i := 0; i < 700; i++ {
		lines = append(lines, LyricLine{At: time.Duration(i) * time.Second, Text: "一句用来测试文章最大行数的歌词"})
	}
	a := fumeBuildArticle(lines, 1200, 700, fumeTestMeasure, "cap")
	if len(a.Blocks) != fumeMaxArticleLines {
		t.Fatalf("文章块数 = %d，期望上限 %d", len(a.Blocks), fumeMaxArticleLines)
	}
}

func TestFumeRomanizationReservesHeight(t *testing.T) {
	plain := []LyricLine{{At: 0, Text: "夜空中最亮的星"}}
	withRoman := []LyricLine{{At: 0, Text: "夜空中最亮的星", Romanization: "Ye kong zhong zui liang de xing"}}
	a1 := fumeBuildArticle(plain, 900, 700, fumeTestMeasure, "roman")
	a2 := fumeBuildArticle(withRoman, 900, 700, fumeTestMeasure, "roman")
	if a2.Blocks[0].RomanH <= 0 || a2.Blocks[0].RomanFont < CaptionSize {
		t.Fatalf("音译测量未保留：%+v", a2.Blocks[0])
	}
	if a2.Blocks[0].H <= a1.Blocks[0].H {
		t.Fatalf("有音译块应更高：%.1f vs %.1f", a2.Blocks[0].H, a1.Blocks[0].H)
	}
}

func TestFumeActiveExtraIntermediateFrames(t *testing.T) {
	a := fumeBuildArticle(fumeTestLines(16), 1100, 624, fumeTestMeasure, "mid")
	source := 8
	from := fumeCameraTargetFor(&a, 0, 0, 1100, 624)
	to := fumeCameraTargetFor(&a, source, 0, 1100, 624)
	st := fumeCameraState{X: from.X, Y: from.Y, Scale: from.Scale, Init: true}
	b := &a.Blocks[a.BySource[source]]
	for i := 0; i < 90; i++ {
		fumeStepCamera(&st, to, 1.0/60, false)
		cam := st.target()
		if !fumeActiveCardFits(b, cam, 1100, 624) {
			continue // 过渡帧不画抽卡底板，只画文字
		}
		extra := fumeActiveBlockExtra(b, cam, 1100, 624)
		cx := float32(550) + (b.X+b.W/2-cam.X)*cam.Scale
		cy := float32(312) + (b.Y+b.H/2-cam.Y)*cam.Scale
		halfW := b.W * cam.Scale * extra / 2
		halfH := b.H * cam.Scale * extra / 2
		if cx-halfW < -0.5 || cx+halfW > 1100.5 || cy-halfH < -0.5 || cy+halfH > 624.5 {
			t.Fatalf("第 %d 帧 active 卡片越界：cx=%.1f cy=%.1f half=%.1fx%.1f extra=%.2f", i, cx, cy, halfW, halfH, extra)
		}
	}
}
