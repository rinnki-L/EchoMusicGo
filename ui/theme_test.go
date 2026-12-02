package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 钉住 Cloudy `ui_kit.go` 的 palette 与 theme 映射，亮/暗两套都验。
func TestAppThemeMatchesCloudyPalette(t *testing.T) {
	for _, dark := range []bool{true, false} {
		p := paletteFor(dark)
		th := themeFor(p)
		if th.Dark != dark {
			t.Fatalf("dark=%v 的 theme.Dark=%v", dark, th.Dark)
		}
		cases := []struct {
			name string
			got  ui.Color
			want ui.Color
		}{
			{"Background/bg", th.Background, p.bg},
			{"Surface/card", th.Surface, p.card},
			{"SurfaceHover", th.SurfaceHover, p.press.Over(p.bg)},
			{"SurfacePressed", th.SurfacePressed, p.press.Over(p.bg)},
			{"Border/hairline", th.Border, p.hairline},
			{"Text", th.Text, p.text},
			{"TextMuted", th.TextMuted, p.muted},
			{"Accent", th.Accent, p.accent},
			{"AccentText", th.AccentText, p.onAccent},
			{"Danger", th.Danger, ui.Hex("#e5484d")},
			{"Warning", th.Warning, ui.Hex("#f59e0b")},
			{"Success", th.Success, ui.Hex("#10b981")},
		}
		for _, c := range cases {
			if c.got != c.want {
				t.Errorf("dark=%v %s = %v, want %v", dark, c.name, c.got, c.want)
			}
		}
		if th.Radius != ControlRadius || th.FontSize != BodySize {
			t.Errorf("Radius/FontSize = %v/%v, want %v/%v",
				th.Radius, th.FontSize, ControlRadius, BodySize)
		}
	}
}

func TestThemeTokensMatchCloudyMetrics(t *testing.T) {
	if CardRadius != 14 || MediaRadius != 8 || ControlRadius != 8 ||
		PaneRadius != 20 || DialogRadius != 26 || PageInset != 40 {
		t.Fatalf("圆角/留白 token 漂移：card=%v media=%v control=%v pane=%v dialog=%v inset=%v",
			CardRadius, MediaRadius, ControlRadius, PaneRadius, DialogRadius, PageInset)
	}
	if TitleSize != 30 || SectionSize != 19 || BodySize != 13.5 || CaptionSize != 12 {
		t.Fatalf("字号 token 漂移：title=%v section=%v body=%v caption=%v",
			TitleSize, SectionSize, BodySize, CaptionSize)
	}
}

// 封面 accent 太暗/太亮时要提亮或压暗，保证 accent 上的字读得清。
func TestPaletteCoverAccentReadable(t *testing.T) {
	dark := paletteFor(true).withAccent(ui.Hex("#101010"))
	if colorLuma(dark.accent) < 0.42 {
		t.Fatalf("深色封面 accent 应被提亮，luma=%v", colorLuma(dark.accent))
	}
	light := paletteFor(false).withAccent(ui.Hex("#f8f8f8"))
	if colorLuma(light.accent) > 0.78 {
		t.Fatalf("浅色封面 accent 应被压暗，luma=%v", colorLuma(light.accent))
	}
}

// 当前播放行用 accent × 0.12（Cloudy selectedTone）。
func TestRowBackgroundUsesSelectedTone(t *testing.T) {
	th := appTheme()
	if got, want := rowBackground(th, true), th.Accent.Alpha(0.12); got != want {
		t.Fatalf("当前播放行底色 = %v, want %v", got, want)
	}
	if rowBackground(th, false) != ui.Transparent {
		t.Fatal("非播放行不应有底色")
	}
}
