package ui

import (
	"image"
	"image/color"
	"runtime"
	"testing"
)

func allocBytes(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// 防的回归：封面取色从固定 64×64 网格改成逐像素遍历/重复解码，加载封面时 CPU
// 与内存暴涨（历史上曾因每帧取色被放大）。
func TestDominantColorAllocationsBounded(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 204, G: 34, B: 34, A: 255})
		}
	}
	if _, ok := dominantColorOf(img); !ok {
		t.Fatal("应取到主色")
	}
	allocs := testing.AllocsPerRun(5, func() { _, _ = dominantColorOf(img) })
	if allocs > 5000 {
		t.Fatalf("dominantColorOf 分配次数 %.0f，期望 ≤ 5000（实测基线 4096，固定 64×64 采样）", allocs)
	}
	if got := allocBytes(func() { _, _ = dominantColorOf(img) }); got > 64<<10 {
		t.Fatalf("dominantColorOf 单次分配 %d B，期望 ≤ 64 KiB（实测基线 16 KiB）", got)
	}
}
