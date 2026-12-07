package ui

import (
	"math"
	"testing"
)

func TestGlassAlphaMapping(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.pal.dark = true
	cases := []struct {
		v    int
		want float32
	}{
		{0, 1},
		{50, 0.675},
		{100, 0.35},
		{150, 0.35},
		{-10, 1},
	}
	for _, c := range cases {
		s.glassOpacity = c.v
		if got := s.glassAlpha(); math.Abs(float64(got-c.want)) > 0.001 {
			t.Fatalf("glassAlpha(%d) = %v, want %v", c.v, got, c.want)
		}
	}
	// 浅色配色有更高的可读性下限。
	s.pal.dark = false
	s.glassOpacity = 100
	if got := s.glassAlpha(); math.Abs(float64(got-0.45)) > 0.001 {
		t.Fatalf("浅色 glassAlpha(100) = %v, want 0.45", got)
	}
}

func TestSetGlassOpacity(t *testing.T) {
	var got []int
	s := newTestShell(ShellDeps{
		SaveGlassOpacity: func(v int) error {
			got = append(got, v)
			return nil
		},
	})
	s.setGlassOpacity(100)
	if s.glassOpacity != 100 || s.glassOff {
		t.Fatalf("设为 100 后 opacity=%d off=%v", s.glassOpacity, s.glassOff)
	}
	s.setGlassOpacity(0)
	if s.glassOpacity != 0 || !s.glassOff {
		t.Fatalf("设为 0 后 opacity=%d off=%v", s.glassOpacity, s.glassOff)
	}
	if len(got) != 2 || got[0] != 100 || got[1] != 0 {
		t.Fatalf("落盘值 = %v", got)
	}
}
