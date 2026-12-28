package ui

// 时计皮肤纯几何/布局表驱动测试：正常、空、长句、窄窗、中英混排、译文、
// 角度与命中。全部用假测量函数，不依赖窗口/字体。

import (
	"math"
	"testing"
	"time"
)

// pendoloFakeMeasure 用简单字宽估算：CJK 每字约 1em，拉丁约 0.55em；
// 超过最大宽度就按行数增加高度，行为与真实换行同向。
func pendoloFakeMeasure(text string, size float32, weight int, maxWidth float32) (float32, float32) {
	if text == "" {
		return 0, 0
	}
	w := float32(0)
	for _, r := range text {
		if r < 128 {
			w += size * 0.55
		} else {
			w += size
		}
	}
	lines := max(1, int(math.Ceil(float64(w/maxWidth))))
	return min(w, maxWidth), float32(lines) * size * 1.2
}

func TestPendoloLayoutForTable(t *testing.T) {
	cases := []struct {
		name       string
		w, h       float32
		detail     int
		wantDetail int
		wantLines  int
		minTextW   float32
		wantRingGT bool
		wantEmpty  bool
	}{
		{name: "正常", w: 1100, h: 566, detail: 2, wantDetail: 2, wantLines: 9, minTextW: 200, wantRingGT: true},
		{name: "窄窗", w: 680, h: 380, detail: 2, wantDetail: 2, wantLines: 7, minTextW: 120, wantRingGT: true},
		{name: "极小", w: 460, h: 300, detail: 1, wantDetail: 1, wantLines: 5, minTextW: 120, wantRingGT: true},
		{name: "空尺寸", w: 0, h: 0, detail: 2, wantEmpty: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := pendoloLayoutFor(tc.w, tc.h, tc.detail)
			if tc.wantEmpty {
				if l.W != 0 || l.DialR != 0 {
					t.Fatalf("空尺寸应返回零布局，得 %+v", l)
				}
				return
			}
			if l.Detail != tc.wantDetail {
				t.Fatalf("Detail=%d，期望 %d", l.Detail, tc.wantDetail)
			}
			if l.LineCount != tc.wantLines {
				t.Fatalf("LineCount=%d，期望 %d", l.LineCount, tc.wantLines)
			}
			if l.TextW < tc.minTextW {
				t.Fatalf("TextW=%v，至少 %v", l.TextW, tc.minTextW)
			}
			if tc.wantRingGT && l.RingR <= l.DialR {
				t.Fatalf("歌词环应大于表盘：Ring=%v Dial=%v", l.RingR, l.DialR)
			}
		})
	}
}

func TestPendoloDetailFor(t *testing.T) {
	cases := []struct {
		w, h    float32
		reduced bool
		want    int
	}{
		{1920, 900, false, 2},
		{1100, 566, false, 2},
		{900, 560, false, 1},
		{680, 430, false, 0},
		{1920, 900, true, 1},
		{680, 430, true, 0},
	}
	for _, tc := range cases {
		if got := pendoloDetailFor(tc.w, tc.h, tc.reduced); got != tc.want {
			t.Errorf("pendoloDetailFor(%v,%v,reduced=%v)=%d want %d", tc.w, tc.h, tc.reduced, got, tc.want)
		}
	}
	if pendoloFrameInterval(2, false) != 33*time.Millisecond || pendoloFrameInterval(0, false) != 66*time.Millisecond {
		t.Fatal("帧间隔档位不符")
	}
	if pendoloFrameInterval(2, true) != 250*time.Millisecond {
		t.Fatal("减弱动效应降到 4fps 并冻结相位")
	}
}

func TestPendoloGearAnglesUseDegrees(t *testing.T) {
	if got := pendoloDegrees(math.Pi); math.Abs(float64(got-180)) > 1e-4 {
		t.Fatalf("pendoloDegrees(pi)=%v，期望 180", got)
	}
	g := pendoloGearAnglesFor(1, 0)
	wantMain := float32(0.10 * 180 / math.Pi)
	if math.Abs(float64(g.Main-wantMain)) > 1e-4 {
		t.Fatalf("主齿轮角度=%v，期望 %v 度（若是 0.1 则仍把弧度当度数）", g.Main, wantMain)
	}
	wantSecond := float32(2 * math.Pi / 15 * 180 / math.Pi)
	if math.Abs(float64(g.Second-wantSecond)) > 1e-4 {
		t.Fatalf("秒轮角度=%v，期望 %v 度", g.Second, wantSecond)
	}
	if g.Main < 5 || g.Main > 6 {
		t.Fatalf("主齿轮 1 秒应转约 5.7°，得 %v", g.Main)
	}
}

func TestPendoloMeasureBlock(t *testing.T) {
	short := pendoloMeasureBlock(pendoloLineSpec{Text: "晴天"}, true, 400, 1, pendoloFakeMeasure)
	long := pendoloMeasureBlock(pendoloLineSpec{Text: "故事的小黄花从出生那年就飘着童年的荡秋千"}, true, 160, 1, pendoloFakeMeasure)
	if long.MainH <= short.MainH {
		t.Fatalf("长句换行后应更高：long=%v short=%v", long.MainH, short.MainH)
	}
	mixed := pendoloMeasureBlock(pendoloLineSpec{Text: "Hello 晴天 world 世界"}, false, 400, 1, pendoloFakeMeasure)
	if mixed.MainH <= 0 || mixed.MainSize <= 0 {
		t.Fatalf("中英混排测量无效：%+v", mixed)
	}
	withSub := pendoloMeasureBlock(pendoloLineSpec{Text: "晴天", Translation: "Sunny day"}, true, 400, 1, pendoloFakeMeasure)
	plain := pendoloMeasureBlock(pendoloLineSpec{Text: "晴天"}, true, 400, 1, pendoloFakeMeasure)
	if withSub.SubH <= 0 || withSub.Height <= plain.Height {
		t.Fatalf("译文应增加块高：withSub=%+v plain=%+v", withSub, plain)
	}
	plainSub := pendoloMeasureBlock(pendoloLineSpec{Text: "晴天", Translation: "Sunny day"}, false, 400, 1, pendoloFakeMeasure)
	withRom := pendoloMeasureBlock(pendoloLineSpec{Text: "晴天", Romanization: "Qing Tian", Translation: "Sunny day"}, false, 400, 1, pendoloFakeMeasure)
	if withRom.RomH <= 0 || withRom.Height <= plainSub.Height {
		t.Fatalf("音译应增加块高：withRom=%+v plainSub=%+v", withRom, plainSub)
	}
	huge := pendoloMeasureBlock(pendoloLineSpec{
		Text:        "很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长",
		Translation: "a very long translation that keeps wrapping far beyond the allowed two lines and should be clipped",
	}, true, 60, 1, pendoloFakeMeasure)
	if huge.MainH > huge.MainSize*1.2*3+0.01 {
		t.Fatalf("正文高度未封顶：%+v", huge)
	}
	if huge.SubH > huge.SubSize*1.2*2+0.01 {
		t.Fatalf("译文高度未封顶：%+v", huge)
	}
}

func TestPendoloArcSlotsTable(t *testing.T) {
	lay := pendoloLayoutFor(1100, 566, 2)
	if lay.RingR <= 0 {
		t.Fatal("布局无效")
	}
	normal := []pendoloLineSpec{{Text: "第一句"}, {Text: "第二句"}, {Text: "第三句"}, {Text: "第四句"}, {Text: "第五句"}}
	slots := pendoloArcSlots(normal, 2, 2, lay, pendoloFakeMeasure)
	if len(slots) != 5 {
		t.Fatalf("正常 5 句应全部可见，得 %d", len(slots))
	}
	var active *pendoloSlot
	for i := range slots {
		if slots[i].Active {
			active = &slots[i]
		}
	}
	if active == nil {
		t.Fatal("没有焦点槽位")
	}
	if math.Abs(float64(active.Angle)) > 1e-4 {
		t.Fatalf("焦点句 angle=%v，应为 0", active.Angle)
	}
	if math.Abs(float64(active.X-(lay.CX+lay.RingR))) > 0.5 {
		t.Fatalf("焦点句应在 0° 环点：X=%v want %v", active.X, lay.CX+lay.RingR)
	}
	if active.TextX != active.X+active.TextGap {
		t.Fatalf("文本左缘与命中边距不一致：TextX=%v X=%v gap=%v", active.TextX, active.X, active.TextGap)
	}
	if active.Alpha < 0.99 {
		t.Fatalf("焦点句 alpha=%v，应接近 1", active.Alpha)
	}

	// anchor 的小数位移让轨道平滑转动：active 从 2 走到 2.5，焦点句上移半个步长。
	moved := pendoloArcSlots(normal, 2, 2.5, lay, pendoloFakeMeasure)
	var movedActive *pendoloSlot
	for i := range moved {
		if moved[i].Active {
			movedActive = &moved[i]
		}
	}
	if movedActive == nil || movedActive.Angle >= -1e-4 {
		t.Fatalf("anchor=2.5 时焦点句应向上（负角），得 %+v", movedActive)
	}

	// 空文档。
	if got := pendoloArcSlots(nil, 0, 0, lay, pendoloFakeMeasure); got != nil {
		t.Fatalf("空文档应返回 nil，得 %d", len(got))
	}

	// 长句会撑开与邻句的角度。
	plain := []pendoloLineSpec{{Text: "短"}, {Text: "短"}, {Text: "短"}}
	long := []pendoloLineSpec{{Text: "短"}, {Text: "很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长"}, {Text: "短"}}
	plainSlots := pendoloArcSlots(plain, 1, 1, lay, pendoloFakeMeasure)
	longSlots := pendoloArcSlots(long, 1, 1, lay, pendoloFakeMeasure)
	find := func(list []pendoloSlot, idx int) *pendoloSlot {
		for i := range list {
			if list[i].Index == idx {
				return &list[i]
			}
		}
		return nil
	}
	pn, ln := find(plainSlots, 2), find(longSlots, 2)
	if pn == nil || ln == nil {
		t.Fatal("长句测试缺少下一条槽位")
	}
	if ln.Angle <= pn.Angle+1e-4 {
		t.Fatalf("长句应把下一条推得更远：plain=%v long=%v", pn.Angle, ln.Angle)
	}

	// 译文进入槽位块高。
	translated := pendoloArcSlots([]pendoloLineSpec{{Text: "晴天", Translation: "Sunny day"}}, 0, 0, lay, pendoloFakeMeasure)
	if len(translated) != 1 || translated[0].Block.SubH <= 0 || translated[0].Height <= translated[0].Block.MainH {
		t.Fatalf("译文未进入布局：%+v", translated)
	}

	// 窄窗只排更少句、文本宽度仍 > 0。
	narrowLay := pendoloLayoutFor(680, 380, 0)
	narrowSlots := pendoloArcSlots(normal, 2, 2, narrowLay, pendoloFakeMeasure)
	if len(narrowSlots) == 0 || narrowLay.LineCount != 7 || narrowLay.TextW <= 0 {
		t.Fatalf("窄窗布局异常：%+v slots=%d", narrowLay, len(narrowSlots))
	}
}

func TestPendoloHitTest(t *testing.T) {
	lay := pendoloLayoutFor(1100, 566, 2)
	specs := []pendoloLineSpec{{Text: "第一句"}, {Text: "第二句"}, {Text: "第三句"}}
	slots := pendoloArcSlots(specs, 1, 1, lay, pendoloFakeMeasure)
	if len(slots) != 3 {
		t.Fatalf("槽位数 %d", len(slots))
	}
	hit := -1
	var target pendoloSlot
	for _, slot := range slots {
		if slot.Active {
			hit = slot.Index
			target = slot
		}
	}
	if got := pendoloHitTest(slots, target.TextX+20, target.TextY+8); got != hit {
		t.Fatalf("命中当前句失败：got=%d want=%d", got, hit)
	}
	if got := pendoloHitTest(slots, lay.CX, lay.CY+lay.DialR*2); got != -1 {
		t.Fatalf("远处不应命中，得 %d", got)
	}
	// 旋转槽位也要命中：按文本本地坐标 (20, 8) 反推屏幕坐标。
	for _, slot := range slots {
		if slot.Active {
			continue
		}
		r := slot.Angle * 0.28
		lx, ly := float32(20), float32(8)
		x := slot.X + lx*float32(math.Cos(float64(r))) - ly*float32(math.Sin(float64(r)))
		y := slot.Y + lx*float32(math.Sin(float64(r))) + ly*float32(math.Cos(float64(r)))
		if got := pendoloHitTest(slots, x, y); got != slot.Index {
			t.Fatalf("旋转槽位 %d 未命中，得 %d", slot.Index, got)
		}
	}
}
