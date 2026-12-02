package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 第一帧不能把 -1 的默认下标当成「用户改选」；点击后要返回 true。
func TestCloudySegmentedSelection(t *testing.T) {
	sel := -1
	var changed bool
	var clicks int
	tt := ui.NewTester(func(c *ui.Context) {
		changed = cloudySegmented(c, &sel, "全部", "男", "女")
		if changed {
			clicks++
		}
	}, 400, 120)

	tt.Frame()
	if changed {
		t.Fatal("第一帧不应触发 changed")
	}
	if sel != 0 {
		t.Fatalf("越界下标应规范到 0，得到 %d", sel)
	}
	tt.Frame()
	if changed {
		t.Fatal("稳定帧不应触发 changed")
	}

	if err := tt.Click("男"); err != nil {
		t.Fatalf("点击「男」失败: %v", err)
	}
	// Click 会构建点击帧和随后的一帧；changed 可能已被重置，用点击计数判断。
	if sel != 1 || clicks == 0 {
		t.Fatalf("点击后 sel=%d clicks=%d，want 1/>0", sel, clicks)
	}
}
