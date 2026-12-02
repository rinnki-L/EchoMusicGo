package ui

// 背景氛围的纯函数与合成测试。

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func sameColor(a, b ui.Color) bool {
	return a.R == b.R && a.G == b.G && a.B == b.B && a.A == b.A
}

func TestAtmosphereGradientStops(t *testing.T) {
	tint := ui.RGB(93, 119, 146)
	g := atmosphereGradient(tint)
	if g.Angle != 180 {
		t.Fatalf("渐变应自上而下（180°），得到 %v", g.Angle)
	}
	if len(g.Stops) != 5 {
		t.Fatalf("上游软件回退是五档渐变，得到 %d 档", len(g.Stops))
	}
	wantAt := []float32{0, 0.22, 0.55, 0.802, 1}
	wantAlpha := []float32{
		atmospherePeak,
		atmospherePeak * 0.94,
		atmosphereMid,
		atmosphereMid * 0.3,
		0,
	}
	for i := range g.Stops {
		if g.Stops[i].At != wantAt[i] {
			t.Errorf("第 %d 档位置=%v, want %v", i, g.Stops[i].At, wantAt[i])
		}
		if want := tint.Alpha(wantAlpha[i]); !sameColor(g.Stops[i].Color, want) {
			t.Errorf("第 %d 档颜色=%+v, want %+v", i, g.Stops[i].Color, want)
		}
	}
}

func TestAtmospherePanelFillIsOpaque(t *testing.T) {
	tint := ui.RGB(151, 102, 96)
	base := paletteFor(true).bg
	g := atmospherePanelFill(tint, base)
	for i, stop := range g.Stops {
		if stop.Color.A != 255 {
			t.Fatalf("面板色标必须不透明：第 %d 档 alpha=%d", i, stop.Color.A)
		}
	}
	// 顶部是 tint 压过底色，底部回到纯底色。
	if sameColor(g.Stops[0].Color, base) {
		t.Fatal("顶部应被主色染过")
	}
	if !sameColor(g.Stops[len(g.Stops)-1].Color, base) {
		t.Fatalf("底部应回到面板底色 %+v，得到 %+v", base, g.Stops[len(g.Stops)-1].Color)
	}
}
