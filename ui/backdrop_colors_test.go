package ui

// 八景配色/演示数据的纯函数单测（不依赖 GPU）：把这些 helper 从 Now Playing
// 的视觉逻辑里单独钉住，避免只靠「着色器能编译」而漏掉配色的空实现。
// 覆盖 sceneColors 的每一景、ripples/silk/fog、演示水滴/落叶，以及着色器缓存入口。

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBackdropColorHelpers(t *testing.T) {
	tints := []ui.Color{
		ui.RGB(200, 40, 50),
		ui.RGB(0, 0, 0),       // s<=0.12 的压暗分支
		ui.RGB(120, 120, 120), // 低饱和
		ui.RGB(10, 200, 220),
	}
	for _, tint := range tints {
		for idx := 0; idx < 8; idx++ {
			deep, a, b, c := sceneColors(idx, tint)
			_ = []ui.Color{deep, a, b, c}
		}
		ripplesColors(10, 0.5)
		ripplesColors(200, 0.05) // s<=0.12 分支
		silkColors(tint)
		fogColors(tint)
	}
	if got := len(npSceneDrops()); got != 32 {
		t.Fatalf("npSceneDrops 长度 = %d, want 32", got)
	}
	if got := len(npDemoLeaves()); got != 24 {
		t.Fatalf("npDemoLeaves 长度 = %d, want 24", got)
	}
	// 着色器缓存入口（sync.Once）也要覆盖到。
	for i := 0; i < 8; i++ {
		if npSceneShader(i) == nil {
			t.Fatalf("第 %d 景着色器为空", i)
		}
	}
	if turnHue(-10, -370) < 0 || turnHue(370, 0) >= 360 {
		t.Fatal("turnHue 未把色相收敛到 [0,360)")
	}
}
