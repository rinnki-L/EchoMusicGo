package ui

import (
	"testing"
)

func TestLyricWindowGeometry(t *testing.T) {
	cases := []struct {
		name            string
		x, y, w, h, dir int
		dx, dy          float32
		wantX, wantY    int
		wantW, wantH    int
	}{
		// 右/下只改尺寸，位置不动。
		{"右下", 100, 200, 900, 200, lyricResizeRight | lyricResizeBottom, 40, 20, 100, 200, 940, 220},
		// 左/上同时改位置：窗口左上角随边移动，右下角保持不动。
		{"左上", 100, 200, 900, 200, lyricResizeLeft | lyricResizeTop, -40, -20, 60, 180, 940, 220},
		// 左/上边缩小：位置向里，尺寸变小。
		{"左上收", 100, 200, 900, 200, lyricResizeLeft | lyricResizeTop, 40, 20, 140, 220, 860, 180},
		// 命中下限 360×96，位置按实际收缩量补，不跳。
		{"下限", 100, 200, 500, 150, lyricResizeLeft | lyricResizeTop, 400, 300, 240, 254, 360, 96},
		// 命中上限 1600×600。
		{"上限", 100, 200, 1500, 500, lyricResizeRight | lyricResizeBottom, 500, 500, 100, 200, 1600, 600},
	}
	for _, c := range cases {
		x, y, w, h := lyricWindowGeometry(c.x, c.y, c.w, c.h, c.dir, c.dx, c.dy)
		if x != c.wantX || y != c.wantY || w != c.wantW || h != c.wantH {
			t.Fatalf("%s: got %d,%d %dx%d want %d,%d %dx%d",
				c.name, x, y, w, h, c.wantX, c.wantY, c.wantW, c.wantH)
		}
	}
}

func TestSetDesktopLyricLockedCallsDeps(t *testing.T) {
	var got []bool
	s := newTestShell(ShellDeps{
		SetDesktopLyricLock: func(on bool) error {
			got = append(got, on)
			return nil
		},
	})
	s.setDesktopLyricLocked(true)
	s.setDesktopLyricLocked(false)
	if s.desktopLyricLocked {
		t.Fatal("解锁后界面状态应为 false")
	}
	if len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("deps 调用 = %v, want [true false]", got)
	}
}

func TestSetDesktopLyricLockedState(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.SetDesktopLyricLockedState(true)
	if !s.desktopLyricLocked {
		t.Fatal("同步锁定状态失败")
	}
}

func TestDesktopLyricWindowSizeLabel(t *testing.T) {
	if got := desktopLyricSizeLabel(0, 0); got != "900 × 160" {
		t.Fatalf("默认尺寸标签 = %q", got)
	}
	if got := desktopLyricSizeLabel(1000, 260); got != "1000 × 260" {
		t.Fatalf("尺寸标签 = %q", got)
	}
}
