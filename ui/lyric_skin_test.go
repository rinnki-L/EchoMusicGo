package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNormalizeLyricSkin(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "cover"},
		{"cover", "cover"},
		{"mono", "mono"},
		{"gold", "gold"},
		{"teal", "teal"},
		{"rose", "rose"},
		{"GOLD", "cover"},
		{"unknown", "cover"},
	}
	for _, c := range cases {
		if got := normalizeLyricSkin(c.in); got != c.want {
			t.Fatalf("normalizeLyricSkin(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if len(lyricSkinLabels()) != len(lyricSkins) {
		t.Fatalf("皮肤标签数量与定义不一致")
	}
}

func TestChooseLyricSkinSaves(t *testing.T) {
	var saved string
	s := newTestShell(ShellDeps{
		SaveLyricSkin: func(skin string) error {
			saved = skin
			return nil
		},
	})
	s.chooseLyricSkin("gold")
	if s.lyricSkin != "gold" || s.lyricSkinPick != lyricSkinIndex("gold") {
		t.Fatalf("选择后 skin=%q pick=%d", s.lyricSkin, s.lyricSkinPick)
	}
	if saved != "gold" {
		t.Fatalf("未落盘，save=%q", saved)
	}
	// 未知值收敛到 cover。
	s.chooseLyricSkin("nope")
	if s.lyricSkin != "cover" || saved != "cover" {
		t.Fatalf("未知皮肤未回退 cover：skin=%q save=%q", s.lyricSkin, saved)
	}
}

func TestLyricSkinColors(t *testing.T) {
	white := ui.RGBA(255, 255, 255, 255)

	// cover 不指定颜色，调用方继续用封面 accent 混色。
	if _, ok := lyricSkinSungColor("cover", white); ok {
		t.Fatal("cover 不应指定固定高亮色")
	}
	// mono 用明度区分已唱/未唱。
	if col, ok := lyricSkinSungColor("mono", white); !ok || col.A == 0 || col.A >= 255 {
		t.Fatalf("mono 高亮色 = %v, 应半透明", col)
	}
	// 固定色皮肤给出不透明颜色，深浅主题各一套。
	for _, key := range []string{"gold", "teal", "rose"} {
		col, ok := lyricSkinSungColor(key, white)
		if !ok || col.A == 0 {
			t.Fatalf("%s 高亮色缺失: %v", key, col)
		}
		d, ok := lyricSkinLineColor(key, true)
		if !ok || d.A == 0 {
			t.Fatalf("%s 深色桌面歌词色缺失", key)
		}
		l, ok := lyricSkinLineColor(key, false)
		if !ok || l.A == 0 || l == d {
			t.Fatalf("%s 浅色桌面歌词色缺失或与深色相同", key)
		}
	}
	if _, ok := lyricSkinLineColor("mono", true); ok {
		t.Fatal("mono 桌面歌词应沿用主题色")
	}
}

func TestSettingsPageShowsLyricSkin(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 1000, 720)
	tt.Frame()
	if !tt.HasText("歌词皮肤") || !tt.HasText("跟随封面") {
		t.Fatalf("设置页缺少歌词皮肤入口：%q", tt.Texts())
	}
}

func TestLyricSkinLineColorsFollowSkin(t *testing.T) {
	sung, unplayed, ok := lyricSkinLineColors("gold", true)
	if !ok || sung != ui.Hex("#F2C879") {
		t.Fatalf("暖金深色已唱色 = %v ok=%v", sung, ok)
	}
	if unplayed.A == 0 || unplayed.A >= sung.A {
		t.Fatalf("暖金未唱应为同色半透明: %v (sung A=%d)", unplayed, sung.A)
	}
	if _, _, ok := lyricSkinLineColors("cover", true); ok {
		t.Fatal("cover 不应由固定色表指定")
	}
	if _, _, ok := lyricSkinLineColors("mono", true); ok {
		t.Fatal("mono 应回退主题黑白")
	}
}
