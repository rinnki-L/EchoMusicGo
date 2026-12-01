package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 钉住上游 EchoMusicNext 的深色语义色（ThemeStore.cpp:113-123）与
// 派生色（ThemeColors.qml:16-33），防止后续改视觉时静默漂移。
func TestAppThemeMatchesUpstreamPalette(t *testing.T) {
	th := appTheme()
	if !th.Dark {
		t.Fatal("应用主题应为深色")
	}
	cases := []struct {
		name string
		got  ui.Color
		want ui.Color
	}{
		{"Background/shell", th.Background, ui.Hex("#171718")},
		{"Surface/card", th.Surface, ui.Hex("#343436")},
		{"SurfaceHover", th.SurfaceHover, ui.Hex("#48484a")},
		{"SurfacePressed", th.SurfacePressed, ui.Hex("#505052")},
		{"Border", th.Border, ui.Hex("#444446")},
		{"Text", th.Text, ui.Hex("#ffffff")},
		{"TextMuted", th.TextMuted, ui.Hex("#bcbcbc")},
		{"Accent", th.Accent, ui.Hex("#0071e3")},
		{"AccentText", th.AccentText, ui.Hex("#ffffff")},
		{"Danger", th.Danger, ui.Hex("#ef4444")},
		{"Warning", th.Warning, ui.Hex("#f59e0b")},
		{"Success", th.Success, ui.Hex("#10b981")},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if th.Radius != ControlRadius || th.FontSize != BodySize {
		t.Errorf("Radius/FontSize = %v/%v, want %v/%v",
			th.Radius, th.FontSize, ControlRadius, BodySize)
	}
}

func TestThemeTokensMatchUpstreamMetrics(t *testing.T) {
	if CardRadius != 10 || MediaRadius != 6 || ControlRadius != 6 || PageInset != 32 {
		t.Fatalf("圆角/留白 token 漂移：card=%v media=%v control=%v inset=%v",
			CardRadius, MediaRadius, ControlRadius, PageInset)
	}
	if TitleSize != 24 || SectionSize != 18 || BodySize != 14 || CaptionSize != 12 {
		t.Fatalf("字号 token 漂移：title=%v section=%v body=%v caption=%v",
			TitleSize, SectionSize, BodySize, CaptionSize)
	}
}

// 当前播放行用 accent × 0.12（ThemeColors.qml:28），不是旧版 0.18。
func TestRowBackgroundUsesSelectedTone(t *testing.T) {
	th := appTheme()
	if got, want := rowBackground(th, true), th.Accent.Alpha(0.12); got != want {
		t.Fatalf("当前播放行底色 = %v, want %v", got, want)
	}
	if rowBackground(th, false) != ui.Transparent {
		t.Fatal("非播放行不应有底色")
	}
}
