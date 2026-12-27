package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNpSkinNormalize(t *testing.T) {
	cases := map[string]string{
		"":          "classic",
		"classic":   "classic",
		"photoWall": "photoWall",
		"bogus":     "classic",
		"PhotoWall": "classic", // 大小写敏感，未知回落
	}
	for in, want := range cases {
		if got := normalizeNpSkin(in); got != want {
			t.Errorf("normalizeNpSkin(%q)=%q want %q", in, got, want)
		}
	}
}

func TestNpSkinIndexAt(t *testing.T) {
	if npSkinIndex("photoWall") != 1 {
		t.Fatalf("photoWall 应是下标 1")
	}
	if npSkinAt(-1).key != "classic" || npSkinAt(99).key != "classic" {
		t.Fatalf("越界应回落 classic")
	}
	if labels := npSkinLabels(); len(labels) != len(npSkins) {
		t.Fatalf("标签数应等于皮肤数")
	}
}

func TestPwLayShortQueueCenters(t *testing.T) {
	// 少量封面：区域比内容大 → 边界 W/H 为 0（居中）。
	l := pwLay(3, 800, 600, 56, 112, 128, 14)
	if l.cols != 3 || l.rows != 1 {
		t.Fatalf("3 张应排成 1 行 3 列，得 %d 行 %d 列", l.rows, l.cols)
	}
	if l.bounds.W != 0 || l.bounds.H != 0 {
		t.Fatalf("短队列边界应为 0，得 %+v", l.bounds)
	}
}

func TestPwLayLongQueueScrollable(t *testing.T) {
	// 大量封面：墙比区域大 → 边界为正，可拖。
	l := pwLay(200, 800, 600, 56, 112, 128, 14)
	if l.bounds.W <= 0 && l.bounds.H <= 0 {
		t.Fatalf("长队列至少一个方向应可拖，得 %+v", l.bounds)
	}
	// clamp 把偏移收进边界。
	p := l.clamp(ui.Point{X: 1e6, Y: 1e6})
	if p.X > l.bounds.X+l.bounds.W+0.01 || p.Y > l.bounds.Y+l.bounds.H+0.01 {
		t.Fatalf("clamp 后应落在边界内，得 %+v 边界 %+v", p, l.bounds)
	}
}

func TestPwCell(t *testing.T) {
	l := pwLayout{tile: 100, gap: 10, pitch: 110, cols: 4, rows: 2}
	if c := l.cell(0); c.X != 0 || c.Y != 0 {
		t.Fatalf("第 0 格应在原点，得 %+v", c)
	}
	if c := l.cell(5); c.X != 110 || c.Y != 110 {
		t.Fatalf("第 5 格应在 (1,1)，得 %+v", c)
	}
}
