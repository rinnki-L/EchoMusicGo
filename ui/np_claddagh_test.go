package ui

// 回环皮肤纯布局函数的 table-driven 单测：几何、弧长压缩、景深、
// 前后句淡出、窄窗降级、纵向堆叠计划、逐字进度与可读旋转角。

import (
	"math"
	"testing"
	"time"
)

func TestCladdaghGeomTable(t *testing.T) {
	cases := []struct {
		name     string
		w, h     float32
		wantFont [2]float32
	}{
		{"wide", 1100, 624, [2]float32{22, 46}},
		{"square", 720, 720, [2]float32{22, 46}},
		{"small", 500, 400, [2]float32{22, 46}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := claddaghGeomFor(tc.w, tc.h)
			if g.rx < 90 || g.ry <= 0 {
				t.Fatalf("半径非法: %+v", g)
			}
			if got := g.ry / g.rx; math.Abs(got-claddaghArcRatio) > 1e-9 {
				t.Fatalf("短轴比 = %v, want %v", got, claddaghArcRatio)
			}
			if g.font < tc.wantFont[0] || g.font > tc.wantFont[1] {
				t.Fatalf("字号 %v 超出 [%v,%v]", g.font, tc.wantFont[0], tc.wantFont[1])
			}
			if g.cy <= 0 || g.cy >= float64(tc.h) {
				t.Fatalf("环心 y=%v 超出内容区", g.cy)
			}
			// 旋转不改变到环心的距离：theta=0 在前端短轴端点。
			x, y := g.point(0)
			if d := math.Hypot(x-g.cx, y-g.cy); math.Abs(d-g.ry) > 1e-9 {
				t.Fatalf("前端点到环心距离 = %v, want %v", d, g.ry)
			}
		})
	}
}

func TestCladdaghMinimumWindowGeometry(t *testing.T) {
	// 640×480 窗口：顶栏 96，内容区高 384。环、译文必须留在底部控件之上。
	const contentH = float32(480 - 96)
	g := claddaghGeomFor(640, contentH)
	controlsTop := float64(contentH - 122)
	if g.cy+g.ry+float64(g.font)*0.95 > controlsTop {
		t.Fatalf("环前端已压到底部控件: %v > %v", g.cy+g.ry+float64(g.font)*0.95, controlsTop)
	}
	// 译文最多两行；按 1.6 倍行高估算，仍应在控件上方。
	transSize := math.Max(13, float64(g.font)*0.42)
	if g.cy+g.ry+float64(g.font)*0.95+transSize*1.6*2 > controlsTop {
		t.Fatalf("两行译文会压到底部控件: %v > %v",
			g.cy+g.ry+float64(g.font)*0.95+transSize*1.6*2, controlsTop)
	}
	if g.cy-g.ry <= 0 {
		t.Fatalf("环心越过内容区顶部: %v", g.cy-g.ry)
	}
}

func TestCladdaghArcPlanTable(t *testing.T) {
	cases := []struct {
		name    string
		widths  []float32
		spacing float32
		radius  float32
		maxSpan float64
		wantLen int
		wantFit float32 // 0 表示不校验
	}{
		{"empty", nil, 0, 100, 3.2, 0, 1},
		{"single", []float32{10}, 0, 100, 3.2, 1, 1},
		{"three", []float32{10, 10, 10}, 2, 100, 3.2, 3, 1},
		{"long", make([]float32, 20), 0, 100, 3.2, 20, 0.16},
		{"invalid-radius", []float32{10}, 0, 0, 3.2, 0, 1},
	}
	cases[3].widths = func() []float32 {
		out := make([]float32, 20)
		for i := range out {
			out[i] = 100
		}
		return out
	}()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := claddaghArcPlanFor(tc.widths, tc.spacing, tc.radius, tc.maxSpan)
			if len(p.Angles) != tc.wantLen {
				t.Fatalf("angles len = %d, want %d", len(p.Angles), tc.wantLen)
			}
			if tc.wantFit != 0 && math.Abs(float64(p.Fit-tc.wantFit)) > 1e-3 {
				t.Fatalf("fit = %v, want %v", p.Fit, tc.wantFit)
			}
			if p.Span > tc.maxSpan+1e-9 {
				t.Fatalf("span %v 超过上限 %v", p.Span, tc.maxSpan)
			}
			for i := 1; i < len(p.Angles); i++ {
				if p.Angles[i] < p.Angles[i-1] {
					t.Fatalf("角度未递增: %v", p.Angles)
				}
			}
			if len(p.Angles) > 1 {
				first, last := p.Angles[0], p.Angles[len(p.Angles)-1]
				if math.Abs(first+last) > 1e-6 {
					t.Fatalf("角度未居中: first=%v last=%v", first, last)
				}
			}
		})
	}
}

func TestCladdaghDepthTable(t *testing.T) {
	cases := []struct {
		theta             float64
		wantDepth         float32
		wantScaleRelative int // -1 小于前端，0 等于，1 大于
	}{
		{0, 1, 0},
		{math.Pi / 2, 0.5, -1},
		{math.Pi, 0, -1},
	}
	for _, tc := range cases {
		d, scale, opacity := claddaghDepth(tc.theta)
		if math.Abs(float64(d-tc.wantDepth)) > 1e-5 {
			t.Fatalf("theta=%v depth=%v want %v", tc.theta, d, tc.wantDepth)
		}
		if scale <= 0 || opacity <= 0 {
			t.Fatalf("theta=%v scale/opacity 应为正: %v/%v", tc.theta, scale, opacity)
		}
		if tc.wantScaleRelative < 0 && scale >= 1.1 {
			t.Fatalf("背面字号应更小: %v", scale)
		}
	}
	if _, s0, o0 := claddaghDepth(0); s0 <= 1 {
		t.Fatalf("前端字号应放大: %v", s0)
	} else if _, sπ, oπ := claddaghDepth(math.Pi); sπ >= s0 || oπ >= o0 {
		t.Fatalf("景深应随角度单调: front=%v/%v back=%v/%v", s0, o0, sπ, oπ)
	}
}

func TestCladdaghLineOpacityTable(t *testing.T) {
	const cur = 3
	cases := []struct {
		name  string
		line  int
		turn  float64
		want  float32
		exact bool
	}{
		{"current", 3, 3 * math.Pi, 1, true},
		{"next-back", 4, 3 * math.Pi, 0.85, true},
		{"past-turned", 2, 3 * math.Pi, 0, true},
		{"far", 1, 3 * math.Pi, 0, true},
		{"transition-current", 3, 2.5 * math.Pi, 1, true},
		{"transition-past", 2, 2.5 * math.Pi, 0.5, true},
	}
	for _, tc := range cases {
		got := claddaghLineOpacity(tc.line, cur, tc.turn)
		if tc.exact {
			if math.Abs(float64(got-tc.want)) > 1e-5 {
				t.Fatalf("%s: opacity=%v want %v", tc.name, got, tc.want)
			}
		} else if got < 0 || got > 1 {
			t.Fatalf("%s: opacity 越界 %v", tc.name, got)
		}
	}
}

func TestCladdaghNarrowTable(t *testing.T) {
	cases := []struct {
		w, h float32
		want bool
	}{
		{639, 720, true},
		{640, 720, false},
		{1100, 720, false},
		{800, 359, true},
		{800, 360, false},
	}
	for _, tc := range cases {
		if got := claddaghNarrow(tc.w, tc.h); got != tc.want {
			t.Fatalf("claddaghNarrow(%v,%v)=%v want %v", tc.w, tc.h, got, tc.want)
		}
	}
}

func TestCladdaghStackPlanTable(t *testing.T) {
	plan := claddaghStackPlan(3, 10)
	if len(plan) != 5 {
		t.Fatalf("应取前后各两句，得 %d 句", len(plan))
	}
	if plan[2].Index != 3 || plan[2].Scale != 1 || plan[2].Opacity != 1 {
		t.Fatalf("当前句应居中放大: %+v", plan[2])
	}
	for i := 0; i < 2; i++ {
		if plan[i].Opacity >= plan[i+1].Opacity {
			t.Fatalf("上方行透明度应递增: %+v", plan)
		}
	}
	if got := claddaghStackPlan(0, 3); got[0].Index != 0 {
		t.Fatalf("首句应在计划首位: %+v", got)
	}
	if got := claddaghStackPlan(0, 0); got != nil {
		t.Fatalf("空列表应返回 nil: %+v", got)
	}
}

func TestCladdaghStackTopsTable(t *testing.T) {
	// 当前句中心落在 centerY；各行不重叠且顺序递增。
	heights := []float32{40, 60, 80, 60, 40}
	tops := claddaghStackTops(heights, 2, 300, 8, 56, 500)
	for i := 1; i < len(tops); i++ {
		if tops[i] < tops[i-1]+heights[i-1]+8-1e-4 {
			t.Fatalf("行重叠或顺序错误: %v", tops)
		}
	}
	if got := tops[2] + heights[2]/2; math.Abs(float64(got-300)) > 1e-3 {
		t.Fatalf("当前句中心 = %v, want 300", got)
	}
	// 当前句偏下时整组上移，不能压到底部。
	tall := []float32{80, 80, 80}
	tops = claddaghStackTops(tall, 1, 300, 8, 56, 360)
	if tops[0] < 56-1e-4 {
		t.Fatalf("整组应被夹到顶部: %v", tops)
	}
	if got := tops[len(tops)-1] + tall[len(tall)-1]; got > 360+1e-4 {
		t.Fatalf("整组溢出底部: bottom=%v", got)
	}
}

func TestCladdaghLineProgressTable(t *testing.T) {
	line := LyricLine{At: 10 * time.Second, Text: "abc"}
	cases := []struct {
		name string
		line LyricLine
		next time.Duration
		pos  time.Duration
		want float64
	}{
		{"before", line, 20 * time.Second, 5 * time.Second, 0},
		{"middle", line, 20 * time.Second, 15 * time.Second, 0.5},
		{"after", line, 20 * time.Second, 25 * time.Second, 1},
		{"no-next-fallback", line, 0, 12500 * time.Millisecond, 0.5},
		{"words-start", LyricLine{At: 0, Words: []LyricWord{
			{At: 0, Duration: time.Second, Text: "a"},
			{At: time.Second, Duration: time.Second, Text: "b"},
			{At: 2 * time.Second, Duration: time.Second, Text: "c"},
		}}, 3 * time.Second, 500 * time.Millisecond, 1.0 / 6},
		{"words-mid", LyricLine{At: 0, Words: []LyricWord{
			{At: 0, Duration: time.Second, Text: "a"},
			{At: time.Second, Duration: time.Second, Text: "b"},
			{At: 2 * time.Second, Duration: time.Second, Text: "c"},
		}}, 3 * time.Second, 1500 * time.Millisecond, 0.5},
	}
	for _, tc := range cases {
		if got := claddaghLineProgress(tc.line, tc.next, tc.pos); math.Abs(got-tc.want) > 1e-3 {
			t.Fatalf("%s: progress=%v want %v", tc.name, got, tc.want)
		}
	}
}

func TestCladdaghWordTurnTable(t *testing.T) {
	cases := []struct {
		progress, span, want float64
	}{
		{0, 2, -1},
		{0.5, 2, 0},
		{1, 2, 1},
		{-0.5, 2, -1},
		{2, 2, 1},
	}
	for _, tc := range cases {
		if got := claddaghWordTurn(tc.progress, tc.span); math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("claddaghWordTurn(%v,%v)=%v want %v", tc.progress, tc.span, got, tc.want)
		}
	}
}

func TestCladdaghReadableAngle(t *testing.T) {
	cases := map[float64]float64{0: 0, 190: 10, -190: -10, 90.5: -89.5, -90.5: 89.5, 45: 45}
	for in, want := range cases {
		if got := claddaghReadableAngle(in); math.Abs(got-want) > 1e-9 {
			t.Fatalf("claddaghReadableAngle(%v)=%v want %v", in, got, want)
		}
	}
}

func TestCladdaghRingTrack(t *testing.T) {
	g := claddaghGeomFor(1100, 624)
	pts := claddaghRingTrack(g, 64)
	if len(pts) != 65 {
		t.Fatalf("采样点数 = %d, want 65", len(pts))
	}
	if pts[0] != pts[len(pts)-1] {
		t.Fatalf("轨道首尾应闭合: %v vs %v", pts[0], pts[len(pts)-1])
	}
}

func TestCladdaghStateStep(t *testing.T) {
	st := claddaghState{}
	now := time.Unix(0, 0)
	st.step(now, 3, true)
	if st.turn != 3 || !st.inited {
		t.Fatalf("首帧应直接落位: %+v", st)
	}
	st.step(now.Add(16*time.Millisecond), 6, true)
	if st.turn <= 3 || st.turn >= 6 {
		t.Fatalf("第二帧应在 3..6 之间缓动: %v", st.turn)
	}
	st.step(now.Add(32*time.Millisecond), 20, true)
	if st.turn != 20 {
		t.Fatalf("跨多句拖动应直接落位: %v", st.turn)
	}
	st.step(now.Add(48*time.Millisecond), 9, false)
	if st.turn != 9 {
		t.Fatalf("关闭动效应直接落位: %v", st.turn)
	}
}
