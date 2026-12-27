package ui

import "testing"

// navIcon 应给「插件」页一个专属图标（此前落到默认的 iconDiscover）。
func TestNavIconPagesPlugins(t *testing.T) {
	if navIcon(pagePlugins) != iconSparkles {
		t.Fatal("插件页侧栏图标应为 iconSparkles")
	}
}
