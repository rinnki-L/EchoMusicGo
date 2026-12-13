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

// TestSegmentedCapsuleStaysInTrack：选中胶囊必须在轨道内、对准当前分段；
// 曾经按轨道局部坐标直接画，整块白色胶囊漂到窗口左边缘。
func TestSegmentedCapsuleStaysInTrack(t *testing.T) {
	s := newTestShell(ShellDeps{})
	sel := 1
	tt := ui.NewTesterWith(func(c *ui.Context) {
		s.applyTheme(c)
		ui.Box(c).Fill().Background(ui.Hex("#141416")).Padding(20).Children(func() {
			cloudySegmentedNamed(c, "seg", &sel, "AAAA", "BBBB", "CCCC")
		})
	}, 480, 160, ui.TesterOptions{Dark: true})

	tt.Frame()
	r, ok := tt.Find("BBBB")
	if !ok {
		t.Fatal("找不到第二个分段")
	}
	img := tt.Image()
	y := int(r.Y + r.H/2)
	for _, x := range []int{int(r.X) + 2, int(r.X+r.W) - 2} {
		if img.RGBAAt(x, y).R < 50 {
			t.Fatalf("胶囊没有覆盖选中分段：x=%d y=%d 是轨道底色", x, y)
		}
	}
}

// TestScrollEdgeFadesBottom：滚动区底部的 ScrollEdge 应把内容渐隐到背景，
// 同时仍让底层按钮可点（PassThrough，不拦指针）。
func TestScrollEdgeFadesBottom(t *testing.T) {
	red := ui.RGB(220, 30, 30)
	clicked := false
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		pageScroll(c, 0, func() {
			ui.Column(c).FillWidth().Children(func() {
				for range 6 {
					ui.Box(c).FillWidth().Height(40).Background(red)
				}
				// 按钮落在底部渐隐区内（视口 300，底部边缘 34）。
				if ui.Button(c, "底部按钮").Height(40).Clicked() {
					clicked = true
				}
			})
		})
	}, 400, 300)
	tt.Frame()
	mid := pixelAt(tt.Image(), 200, 100)
	nearBottom := pixelAt(tt.Image(), 200, 292)
	if mid == nearBottom {
		t.Fatalf("底部边缘没有渐隐：%v == %v", mid, nearBottom)
	}
	if err := tt.Click("底部按钮"); err != nil {
		t.Fatalf("点击底部按钮失败: %v", err)
	}
	if !clicked {
		t.Fatal("底部边缘拦住了按钮点击")
	}
}
