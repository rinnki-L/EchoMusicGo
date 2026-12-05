package ui

import "testing"

// 播放模式按钮的图标必须随模式切换：回归「文字/提示变了、图标一直是循环」。
func TestPlayModeIconFollowsMode(t *testing.T) {
	seen := map[any]string{}
	for _, mode := range playModeOrder {
		icon := playModeIcon(mode)
		if other, ok := seen[icon]; ok {
			t.Fatalf("模式 %s 与 %s 用了同一个图标", mode, other)
		}
		seen[icon] = mode
	}
	if playModeIcon("unknown") != iconModeSequence {
		t.Fatal("未知模式应回落到顺序图标")
	}
}
