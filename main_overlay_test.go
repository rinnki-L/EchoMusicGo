package main

import (
	"strings"
	"testing"
)

func TestOverlaySupportHint(t *testing.T) {
	cases := []struct {
		name       string
		isWayland  bool
		libPresent bool
		wantShow   bool
	}{
		{"wayland-missing", true, false, true},
		{"wayland-present", true, true, false},
		{"x11-missing", false, false, false},
		{"x11-present", false, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			msg, show := overlaySupportHint(c.isWayland, c.libPresent)
			if show != c.wantShow {
				t.Fatalf("show=%v want %v", show, c.wantShow)
			}
			if c.wantShow && !strings.Contains(msg, "gtk-layer-shell") {
				t.Fatalf("提示应含 gtk-layer-shell 安装指引: %q", msg)
			}
			if !c.wantShow && msg != "" {
				t.Fatalf("不应有提示: %q", msg)
			}
		})
	}
}
