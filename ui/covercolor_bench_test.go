package ui

import (
	"image"
	"image/color"
	"testing"
)

// 封面取色在每次加载封面时执行一次；基准覆盖 64×64 网格采样与 18 桶投票。
func BenchmarkDominantColorOf(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 204, G: 34, B: 34, A: 255})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := dominantColorOf(img); !ok {
			b.Fatal("应取到主色")
		}
	}
}
