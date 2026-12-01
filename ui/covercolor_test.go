package ui

// 封面取色/氛围色的纯计算测试：固定图片向量 + 上游 AccentPalette 的黄金值。
// 不碰网络、不启窗口。

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestDominantColorPicksSaturatedArea：灰色底不投票，饱和红块胜出。
func TestDominantColorPicksSaturatedArea(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
		}
	}
	for y := 10; y < 40; y++ {
		for x := 10; x < 40; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 204, G: 34, B: 34, A: 255})
		}
	}
	got, ok := dominantColor(pngOf(t, img))
	if !ok {
		t.Fatal("饱和红块应能取到主色")
	}
	if got.R < 150 || got.G > 90 || got.B > 90 {
		t.Fatalf("主色应接近 #cc2222，得到 %+v", got)
	}
}

// TestDominantColorRejectsAchromatic：整张灰图没有可用主色，调用方回退主题色。
func TestDominantColorRejectsAchromatic(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 90, G: 90, B: 90, A: 255})
		}
	}
	if _, ok := dominantColor(pngOf(t, img)); ok {
		t.Fatal("灰图不应给出主色")
	}
}

// TestDominantColorRejectsTransparent：全透明像素按上游规则（alpha<200）跳过。
func TestDominantColorRejectsTransparent(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 100})
		}
	}
	if _, ok := dominantColor(pngOf(t, img)); ok {
		t.Fatal("全透明像素不应给出主色")
	}
}

// TestAtmosphereColorGolden 钉住 AccentPalette.cpp:137-156 的 atmosphere：
// Oklab 明度 0.56、彩度 ≤0.065。黄金值由同一算法独立实现（Python 直译）算出。
func TestAtmosphereColorGolden(t *testing.T) {
	cases := []struct {
		in   uint32
		want uint32
	}{
		{0x4879ab, 0x5d7792}, // 93,119,146
		{0x0071e3, 0x5b769b}, // 91,118,155
		{0xcc2222, 0x976660}, // 151,102,96
	}
	for _, tc := range cases {
		got := atmosphereColorOf(rgbColor(tc.in))
		if got.R != uint8(tc.want>>16) || got.G != uint8(tc.want>>8) || got.B != uint8(tc.want) {
			t.Errorf("atmosphere(%#06x)=%+v, want %#06x", tc.in, got, tc.want)
		}
	}
}

func rgbColor(v uint32) ui.Color {
	return ui.RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}

// TestCoverShapeRadius 固定三档语义：6 / 10 / w/2。
func TestCoverShapeRadius(t *testing.T) {
	if got := CoverMedia.radius(96); got != MediaRadius {
		t.Fatalf("CoverMedia radius=%v", got)
	}
	if got := CoverCard.radius(138); got != CardRadius {
		t.Fatalf("CoverCard radius=%v", got)
	}
	if got := CoverCircle.radius(88); got != 44 {
		t.Fatalf("CoverCircle radius=%v", got)
	}
}
