package ui

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func dioTestMeasure(text string, size float32, weight int) (float32, float32) {
	n := float32(len([]rune(text)))
	w := n * size * 0.62
	if weight >= 700 {
		w *= 1.05
	}
	return w, size * 1.28
}

// dioCJKMeasure 接近真实中文歌词字宽：CJK 约 1em，拉丁约 0.55em。
func dioCJKMeasure(text string, size float32, weight int) (float32, float32) {
	w := float32(0)
	for _, r := range text {
		switch {
		case r > 127:
			w += size
		case r == ' ' || r == '\t':
			w += size * 0.3
		default:
			w += size * 0.55
		}
	}
	if weight >= 700 {
		w *= 1.02
	}
	return w, size * 1.25
}

func dioTestLines(texts ...string) []LyricLine {
	out := make([]LyricLine, len(texts))
	for i, text := range texts {
		out[i] = LyricLine{At: time.Duration(i) * 5 * time.Second, Text: text}
	}
	return out
}

func dioFindPlane(planes []dioTextPlane, line int, kind dioTextKind) (dioTextPlane, bool) {
	for _, pl := range planes {
		if pl.Line == line && pl.Kind == kind {
			return pl, true
		}
	}
	return dioTextPlane{}, false
}

func TestDioQualityFor(t *testing.T) {
	cases := []struct {
		name    string
		w, h    float32
		reduce  bool
		motion  int
		level   int
		maxFPS  int
		points  int
		reflect bool
	}{
		{"full", 1200, 800, false, motionFull, dioQualityFull, 30, 640, true},
		{"medium", 900, 600, false, motionFull, dioQualityReduced, 20, 390, true},
		{"small", 640, 420, false, motionFull, dioQualityReduced, 15, 200, false},
		{"smallLite", 640, 420, false, motionLite, dioQualityReduced, 15, 200, false},
		{"lite", 1200, 800, false, motionLite, dioQualityReduced, 15, 260, true},
		{"reduce", 1200, 800, true, motionFull, dioQualityMinimal, 8, 96, false},
		{"motionOff", 1200, 800, false, motionOff, dioQualityMinimal, 8, 96, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := dioQualityFor(tc.w, tc.h, tc.reduce, tc.motion)
			if q.Level != tc.level {
				t.Fatalf("level=%d want %d", q.Level, tc.level)
			}
			if q.FPS > tc.maxFPS {
				t.Fatalf("fps=%d want <=%d", q.FPS, tc.maxFPS)
			}
			if got := dioPointTotal(q); got != tc.points {
				t.Fatalf("points=%d want %d", got, tc.points)
			}
			if q.Reflect != tc.reflect {
				t.Fatalf("reflect=%v want %v", q.Reflect, tc.reflect)
			}
		})
	}
}

func TestDioProjectIdentity(t *testing.T) {
	cam := dioCamera{FOV: 60}
	const w, h = 800.0, 600.0
	focal := (h * 0.5) / float32(math.Tan(30*math.Pi/180))
	cases := []struct {
		name string
		p    dioVec3
		x, y float32
		vis  bool
	}{
		{"center", dioVec3{X: 0, Y: 0, Z: 10}, 400, 300, true},
		{"right", dioVec3{X: 1, Y: 0, Z: 10}, 400 + focal/10, 300, true},
		{"up", dioVec3{X: 0, Y: 1, Z: 10}, 400, 300 - focal/10, true},
		{"behind", dioVec3{X: 0, Y: 0, Z: -1}, 0, 0, false},
		{"farOutside", dioVec3{X: 2000, Y: 0, Z: 10}, 0, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := dioProject(cam, tc.p, w, h)
			if got.Visible != tc.vis {
				t.Fatalf("visible=%v want %v (%+v)", got.Visible, tc.vis, got)
			}
			if !tc.vis {
				return
			}
			if math.Abs(float64(got.X-tc.x)) > 0.5 || math.Abs(float64(got.Y-tc.y)) > 0.5 {
				t.Fatalf("投影=(%.2f,%.2f) want (%.2f,%.2f)", got.X, got.Y, tc.x, tc.y)
			}
			if math.Abs(float64(got.Scale-focal/10)) > 0.01 {
				t.Fatalf("scale=%.3f want %.3f", got.Scale, focal/10)
			}
		})
	}
}

func TestDioProjectCameraRotation(t *testing.T) {
	cam := dioCamera{Yaw: 0.2, Pitch: 0.1, FOV: 60}
	center := dioProject(cam, dioVec3{Z: 10}, 800, 600)
	straight := dioProject(dioCamera{FOV: 60}, dioVec3{Z: 10}, 800, 600)
	if !center.Visible {
		t.Fatal("旋转后中心点应可见")
	}
	if math.Abs(float64(center.X-straight.X)) < 1 || math.Abs(float64(center.Y-straight.Y)) < 1 {
		t.Fatalf("偏航/俯仰应移动投影：%+v vs %+v", center, straight)
	}
}

func TestDioCameraAt(t *testing.T) {
	a := dioCameraAt(3.5, 1.2, 77)
	b := dioCameraAt(3.5, 1.2, 77)
	if a != b {
		t.Fatalf("相机应确定性：%+v vs %+v", a, b)
	}
	c := dioCameraAt(9, 1.2, 77)
	if math.Abs(float64(c.Pos.X-a.Pos.X)) < 0.02 && math.Abs(float64(c.Pos.Y-a.Pos.Y)) < 0.02 {
		t.Fatalf("进度变化应移动相机：%+v vs %+v", a.Pos, c.Pos)
	}
	d := dioCameraAt(3.5, 4.8, 77)
	if math.Abs(float64(d.Pos.X-a.Pos.X)) < 0.005 && math.Abs(float64(d.Pos.Y-a.Pos.Y)) < 0.005 {
		t.Fatalf("时间变化应给相机加轻微漂移：%+v vs %+v", a.Pos, d.Pos)
	}
	for _, cam := range []dioCamera{a, c, d} {
		if math.Abs(float64(cam.Yaw)) > 0.12 || math.Abs(float64(cam.Pitch)) > 0.08 {
			t.Fatalf("偏航/俯仰过大：%+v", cam)
		}
		if cam.FOV != dioDefaultFOV {
			t.Fatalf("FOV=%v want %v", cam.FOV, dioDefaultFOV)
		}
	}
}

func TestDioStagePoint(t *testing.T) {
	const seed = 42
	cur := dioStagePoint(0, seed)
	if math.Abs(float64(cur.X)) > 0.001 || math.Abs(float64(cur.Y)) > 0.001 {
		t.Fatalf("当前句应在镜头正前方：%+v", cur)
	}
	if math.Abs(float64(cur.Z-dioStageRadius)) > 0.001 {
		t.Fatalf("当前句深度=%v want %v", cur.Z, dioStageRadius)
	}
	prev := dioStagePoint(-1, seed)
	next := dioStagePoint(1, seed)
	if prev.Y <= 0 || next.Y >= 0 {
		t.Fatalf("前句应在上、后句应在下：prev=%+v next=%+v", prev, next)
	}
	if prev.X >= 0 || next.X <= 0 {
		t.Fatalf("前句应偏左、后句应偏右：prev=%+v next=%+v", prev, next)
	}
	if prev.Z <= cur.Z || next.Z <= cur.Z {
		t.Fatalf("前后句都应比当前句更远：cur=%+v prev=%+v next=%+v", cur, prev, next)
	}
	far := dioStagePoint(2, seed)
	if far.Z <= next.Z {
		t.Fatalf("更远的行应继续后退：next=%+v far=%+v", next, far)
	}
}

func TestDioLayoutTextNormal(t *testing.T) {
	lines := dioTestLines("故事的小黄花", "从出生那年就飘着", "童年的荡秋千", "随记忆一直晃到现在")
	planes := dioLayoutText(lines, 1, 0.25, 1100, 700, 42, dioQuality{Level: dioQualityFull},
		dioCamera{FOV: dioDefaultFOV}, dioTestMeasure)
	if len(planes) == 0 {
		t.Fatal("正常歌词应产生字块")
	}
	active, ok := dioFindPlane(planes, 1, dioTextLyric)
	if !ok || !active.Active {
		t.Fatalf("第 1 行应为当前句：%+v", active)
	}
	if active.Opacity < 0.99 {
		t.Fatalf("当前句应最亮，opacity=%v", active.Opacity)
	}
	prev, ok := dioFindPlane(planes, 0, dioTextLyric)
	if !ok {
		t.Fatal("应显示前一句")
	}
	if prev.Active || prev.Opacity >= active.Opacity {
		t.Fatalf("前一句应压暗且非当前：%+v active=%+v", prev, active)
	}
	if prev.Font >= active.Font {
		t.Fatalf("当前句字号应最大：prev=%v active=%v", prev.Font, active.Font)
	}
	for _, pl := range planes {
		if pl.Kind == dioTextLyric && (pl.W > 1100*dioTextFitWidth+1 || pl.H <= 0) {
			t.Fatalf("字块溢出：%+v", pl)
		}
		if pl.Text == "" {
			t.Fatalf("字块文本为空：%+v", pl)
		}
	}
}

func TestDioHasText(t *testing.T) {
	if dioHasText(nil) || dioHasText([]LyricLine{{Text: "  "}, {Text: "\t"}}) {
		t.Fatal("空/空白歌词不应判定为有字")
	}
	if !dioHasText([]LyricLine{{Text: ""}, {Text: "有字"}}) {
		t.Fatal("有字歌词应判定为有字")
	}
}

func TestDioLayoutTextEmpty(t *testing.T) {
	if got := dioLayoutText(nil, 0, 0, 800, 600, 1, dioQuality{}, dioCamera{FOV: dioDefaultFOV}, dioTestMeasure); got != nil {
		t.Fatalf("空歌词应返回 nil，得 %d", len(got))
	}
	if got := dioLayoutText([]LyricLine{{At: 0, Text: "   "}}, 0, 0, 800, 600, 1, dioQuality{}, dioCamera{FOV: dioDefaultFOV}, dioTestMeasure); len(got) != 0 {
		t.Fatalf("只有空白也应返回空，得 %d", len(got))
	}
}

func TestDioLayoutTextIntro(t *testing.T) {
	lines := dioTestLines("第一句", "第二句")
	planes := dioLayoutText(lines, -1, 0, 800, 600, 9, dioQuality{Level: dioQualityFull},
		dioCamera{FOV: dioDefaultFOV}, dioTestMeasure)
	if len(planes) == 0 {
		t.Fatal("前奏应显示第一句")
	}
	for _, pl := range planes {
		if pl.Active {
			t.Fatalf("前奏没有当前句：%+v", pl)
		}
	}
	first, ok := dioFindPlane(planes, 0, dioTextLyric)
	if !ok || first.Opacity > 0.7 {
		t.Fatalf("前奏第一句应压暗：%+v", first)
	}
}

func TestDioLayoutTextLongAndNarrow(t *testing.T) {
	long := strings.Repeat("很长的一句歌词", 9)
	lines := []LyricLine{{At: 0, Text: long}}
	cases := []struct {
		name string
		w, h float32
	}{
		{"long", 1100, 700},
		{"narrow", 360, 600},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			planes := dioLayoutText(lines, 0, 0, tc.w, tc.h, 3, dioQuality{Level: dioQualityFull},
				dioCamera{FOV: dioDefaultFOV}, dioTestMeasure)
			if len(planes) == 0 {
				t.Fatal("长句应仍有字块")
			}
			pl := planes[0]
			if pl.W > tc.w*dioTextFitWidth+2 {
				t.Fatalf("长句未收进宽度：W=%v max=%v font=%v", pl.W, tc.w*dioTextFitWidth, pl.Font)
			}
			if pl.Font < dioTextMinFont {
				t.Fatalf("字号低于下限：%v", pl.Font)
			}
		})
	}
}

func TestDioTextRowsTailSafeWidth(t *testing.T) {
	rows := dioTextRows(strings.Repeat("这是一段很长的歌词", 20), 11, 180, dioCJKMeasure)
	if len(rows) == 0 {
		t.Fatal("长句未拆行")
	}
	for i, row := range rows {
		w, _ := dioCJKMeasure(row, 11, 700)
		if w > 180.01 {
			t.Fatalf("第 %d 行超过安全宽度：w=%.1f text=%q", i, w, row)
		}
	}
}

func TestDioTextMaxWidthAt(t *testing.T) {
	cases := []struct {
		name           string
		projX, w, want float32
	}{
		{"center", 320, 640, 550.4},
		{"right edge shifts", 600, 640, 550.4},
		{"right side usable", 450, 640, 360},
		{"tiny window", 10, 360, 309.6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := dioTextMaxWidthAt(tc.projX, tc.w); math.Abs(float64(got-tc.want)) > 0.1 {
				t.Fatalf("maxWidthAt(%v,%v)=%v want %v", tc.projX, tc.w, got, tc.want)
			}
		})
	}
}

func TestDioClampTextX(t *testing.T) {
	cases := []struct {
		name          string
		projX, blockW float32
		w, want       float32
	}{
		{"center", 320, 200, 640, 320},
		{"right edge", 600, 400, 640, 430},
		{"left edge", 10, 100, 640, 60},
		{"too wide", 320, 700, 640, 320},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := dioClampTextX(tc.projX, tc.blockW, tc.w); math.Abs(float64(got-tc.want)) > 0.01 {
				t.Fatalf("clamp(%v,%v,%v)=%v want %v", tc.projX, tc.blockW, tc.w, got, tc.want)
			}
		})
	}
}

// 真实 CJK 字宽 + 非零相机横向偏移：每块必须整块落在 [0,w] 内，副行也要
// 和主句共用安全宽度、该换行时换行。
func TestDioLayoutTextSafeWidthCJK(t *testing.T) {
	cams := []dioCamera{
		{Yaw: 0.24, Pitch: 0.07, Pos: dioVec3{X: -0.7, Y: 0.3}, FOV: dioDefaultFOV},
		{Yaw: -0.24, Pitch: -0.05, Pos: dioVec3{X: 0.7, Y: -0.3}, FOV: dioDefaultFOV},
	}
	sizes := []struct {
		w, h float32
	}{{640, 620}, {360, 600}}
	for ci, cam := range cams {
		for si, size := range sizes {
			t.Run(fmt.Sprintf("cam%d-size%d", ci, si), func(t *testing.T) {
				longLines := []LyricLine{{
					At: 0, Text: strings.Repeat("随记忆一直晃到现在", 9),
					Translation: strings.Repeat("很长的译文", 12), Romanization: "sui ji yi yi zhi huang dao xian zai",
				}}
				planes := dioLayoutText(longLines, 0, 0, size.w, size.h, 17,
					dioQuality{Level: dioQualityFull}, cam, dioCJKMeasure)
				if len(planes) == 0 {
					t.Fatal("长句未生成字块")
				}
				emphasis := 0
				translationRows := 0
				for _, pl := range planes {
					left, right := pl.X-pl.W/2, pl.X+pl.W/2
					if left < -0.01 || right > size.w+0.01 {
						t.Fatalf("字块越界：line=%d kind=%d text=%q left=%.2f right=%.2f w=%.0f",
							pl.Line, pl.Kind, pl.Text, left, right, size.w)
					}
					if pl.W > dioTextMaxWidth(size.w)+0.1 {
						t.Fatalf("字块超出安全宽度：line=%d kind=%d W=%.2f max=%.2f",
							pl.Line, pl.Kind, pl.W, dioTextMaxWidth(size.w))
					}
					if pl.Emphasis {
						emphasis++
					}
					if pl.Kind == dioTextTranslation {
						translationRows++
					}
				}
				if emphasis != 1 {
					t.Fatalf("当前句应只有一条强调线/标记，得 %d", emphasis)
				}
				if translationRows < 2 {
					t.Fatalf("长译文应换行，得 %d 行", translationRows)
				}

				normalLines := []LyricLine{{At: 0, Text: "故事的小黄花"}}
				normal := dioLayoutText(normalLines, 0, 0, size.w, size.h, 17,
					dioQuality{Level: dioQualityFull}, cam, dioCJKMeasure)
				if len(normal) == 0 {
					t.Fatal("普通句未生成字块")
				}
				pl := normal[0]
				left, right := pl.X-pl.W/2, pl.X+pl.W/2
				if left < -0.01 || right > size.w+0.01 {
					t.Fatalf("普通句越界：left=%.2f right=%.2f w=%.0f", left, right, size.w)
				}
			})
		}
	}
}

func TestDioLayoutTextMixedAndTranslation(t *testing.T) {
	lines := []LyricLine{{
		At: 0, Text: "Hello 世界 mixed 歌词", Translation: "你好世界", Romanization: "ni hao",
	}, {At: 5 * time.Second, Text: "第二句"}}
	planes := dioLayoutText(lines, 0, 0, 900, 640, 7, dioQuality{Level: dioQualityFull},
		dioCamera{FOV: dioDefaultFOV}, dioTestMeasure)
	active, ok := dioFindPlane(planes, 0, dioTextLyric)
	if !ok || active.Text != "Hello 世界 mixed 歌词" {
		t.Fatalf("中英混排文本被改写：%+v", active)
	}
	trans, ok := dioFindPlane(planes, 0, dioTextTranslation)
	if !ok {
		t.Fatal("译文未生成字块")
	}
	if trans.Y <= active.Y+active.H/2 {
		t.Fatalf("译文应在主句下方：main=%+v trans=%+v", active, trans)
	}
	if trans.Font >= active.Font || trans.Opacity >= active.Opacity {
		t.Fatalf("译文应更小更淡：main=%+v trans=%+v", active, trans)
	}
	roman, ok := dioFindPlane(planes, 0, dioTextRomanization)
	if !ok || roman.Y <= trans.Y {
		t.Fatalf("音译应排在译文下方：trans=%+v roman=%+v", trans, roman)
	}
}

func TestDioHitLine(t *testing.T) {
	lines := dioTestLines("第一句", "第二句", "第三句")
	planes := dioLayoutText(lines, 1, 0, 1000, 640, 12, dioQuality{Level: dioQualityFull},
		dioCamera{FOV: dioDefaultFOV}, dioTestMeasure)
	active, _ := dioFindPlane(planes, 1, dioTextLyric)
	if got := dioHitLine(planes, active.X, active.Y); got != 1 {
		t.Fatalf("命中当前句=%d want 1", got)
	}
	prev, _ := dioFindPlane(planes, 0, dioTextLyric)
	if got := dioHitLine(planes, prev.X, prev.Y); got != 0 {
		t.Fatalf("命中前句=%d want 0", got)
	}
	if got := dioHitLine(planes, -5000, -5000); got != -1 {
		t.Fatalf("空白处应 miss，得 %d", got)
	}
	overlap := []dioTextPlane{
		{Line: 1, Kind: dioTextLyric, X: 100, Y: 100, W: 200, H: 40, Depth: 8, Hit: true},
		{Line: 2, Kind: dioTextLyric, X: 100, Y: 100, W: 200, H: 40, Depth: 5, Hit: true},
	}
	if got := dioHitLine(overlap, 100, 100); got != 2 {
		t.Fatalf("重叠时应命中更近的行，得 %d", got)
	}
}

func TestDioLineFrac(t *testing.T) {
	lines := dioTestLines("a", "b", "c")
	cases := []struct {
		cur  int
		pos  time.Duration
		want float32
	}{
		{0, 0, 0},
		{0, 2500 * time.Millisecond, 0.5},
		{1, 7500 * time.Millisecond, 0.5},
		{2, 12 * time.Second, 0},
		{-1, 3 * time.Second, 0},
	}
	for _, tc := range cases {
		if got := dioLineFrac(lines, tc.cur, tc.pos); math.Abs(float64(got-tc.want)) > 0.001 {
			t.Fatalf("frac(cur=%d,pos=%v)=%v want %v", tc.cur, tc.pos, got, tc.want)
		}
	}
}

func TestDioBuildScene(t *testing.T) {
	q := dioQualityFor(1200, 800, false, motionFull)
	a := dioBuildScene(1234, q)
	b := dioBuildScene(1234, q)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("同 seed/画质应生成完全相同的布景")
	}
	c := dioBuildScene(1235, q)
	if reflect.DeepEqual(a, c) {
		t.Fatal("不同 seed 应生成不同布景")
	}
	if got := dioScenePointCount(a); got != dioPointTotal(q) {
		t.Fatalf("点数=%d want %d", got, dioPointTotal(q))
	}
	for _, f := range a.Formations {
		if len(f.Points) == 0 || f.Radius <= 0 || f.StretchY <= 0 {
			t.Fatalf("基元为空或尺寸非法：%+v", f)
		}
		for _, pt := range f.Points {
			if math.IsNaN(float64(pt.X)) || math.IsNaN(float64(pt.Y)) || math.IsNaN(float64(pt.Z)) {
				t.Fatalf("点含 NaN：%+v", pt)
			}
		}
	}
	// 小画质仍应保持可辨认的基元数。
	small := dioQualityFor(500, 400, false, motionFull)
	sc := dioBuildScene(9, small)
	if len(sc.Formations) < 3 || dioScenePointCount(sc) > dioPointTotal(small) {
		t.Fatalf("小画质点云异常：%d formations %d points", len(sc.Formations), dioScenePointCount(sc))
	}
}

func TestDioWrapTravel(t *testing.T) {
	cases := []struct {
		z, travel, want float32
	}{
		{5, 0, 5},
		{5, 4, 31},
		{2, 0, 2},
		{33, 0, 3},
		{10, 100, 30},
	}
	for _, tc := range cases {
		got := dioWrapTravel(tc.z, tc.travel, 30, 2)
		if math.Abs(float64(got-tc.want)) > 0.001 {
			t.Fatalf("wrap(%v,%v)=%v want %v", tc.z, tc.travel, got, tc.want)
		}
		if got < 2 || got >= 32 {
			t.Fatalf("wrap 结果越界：%v", got)
		}
	}
}

func TestDioTextCache(t *testing.T) {
	var c dioTextCache
	calls := 0
	fn := func(text string, size float32, weight int) (float32, float32) {
		calls++
		return float32(len(text)) * size, size
	}
	w1, h1 := c.measure(fn, "歌词", 30, 700)
	w2, h2 := c.measure(fn, "歌词", 30, 700)
	if calls != 1 || w1 != w2 || h1 != h2 {
		t.Fatalf("同键应只测量一次：calls=%d %v/%v %v/%v", calls, w1, h1, w2, h2)
	}
	_, _ = c.measure(fn, "歌词", 31, 700)
	if calls != 2 {
		t.Fatalf("不同字号应重新测量：calls=%d", calls)
	}
}

func TestDioSongSeed(t *testing.T) {
	doc := &LyricDoc{Lines: []LyricLine{{Text: "第一句"}}}
	a := dioSongSeed("song-a", doc)
	b := dioSongSeed("song-a", doc)
	if a != b {
		t.Fatal("同歌同词 seed 应稳定")
	}
	if a == dioSongSeed("song-b", doc) {
		t.Fatal("不同歌 seed 应不同")
	}
	if dioSongSeed("same", &LyricDoc{Lines: []LyricLine{{Text: "甲"}}}) ==
		dioSongSeed("same", &LyricDoc{Lines: []LyricLine{{Text: "乙"}}}) {
		t.Fatal("不同首句应影响 seed")
	}
}
