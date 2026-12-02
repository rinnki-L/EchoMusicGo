package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Cloudy 外观设置：模式覆盖系统亮暗、强调色优先于封面色，且通过 deps 落盘。

func TestAppearanceThemeOverridesSystem(t *testing.T) {
	s := newTestShell(ShellDeps{})
	var gotDark bool
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(ui.DarkTheme())
		gotDark = s.applyTheme(c).dark
	}, 200, 100)

	s.themeMode = 0 // 跟随系统
	tt.Frame()
	if !gotDark {
		t.Fatal("跟随系统时应为暗色")
	}
	s.themeMode = 1 // 亮色
	tt.Frame()
	if gotDark {
		t.Fatal("选亮色后不应为暗色")
	}
	s.themeMode = 2 // 暗色
	tt.Frame()
	if !gotDark {
		t.Fatal("选暗色后应为暗色")
	}
}

func TestAppearancePersists(t *testing.T) {
	var savedTheme, savedAccent string
	saves := 0
	s := newTestShell(ShellDeps{
		LoadAppearance: func() (string, string, error) { return "dark", "#0071e3", nil },
		SaveAppearance: func(theme, accent string) error {
			saves++
			savedTheme, savedAccent = theme, accent
			return nil
		},
	})
	if s.themeMode != 2 || s.accentHex != "#0071e3" {
		t.Fatalf("外观偏好未读入：mode=%d accent=%q", s.themeMode, s.accentHex)
	}
	s.chooseTheme(1)
	if s.themeMode != 1 || savedTheme != "light" {
		t.Fatalf("主题未保存：mode=%d saved=%q", s.themeMode, savedTheme)
	}
	s.chooseAccent("#e5484d", ui.Hex("#e5484d"))
	if s.accentHex != "#e5484d" || savedAccent != "#e5484d" || s.chosenAccent.A == 0 {
		t.Fatalf("强调色未保存：hex=%q saved=%q color=%+v", s.accentHex, savedAccent, s.chosenAccent)
	}
	if saves != 2 {
		t.Fatalf("保存次数 = %d, want 2", saves)
	}
}

func TestParseAccentRejectsGarbage(t *testing.T) {
	for _, in := range []string{"", "red", "#fff", "#gggggg", "  #12345 "} {
		if c := parseAccent(in); c.A != 0 {
			t.Errorf("parseAccent(%q) 应返回透明，得到 %+v", in, c)
		}
	}
	if c := parseAccent("#0071e3"); c.A == 0 {
		t.Fatal("合法 #rrggbb 被拒绝")
	}
}
