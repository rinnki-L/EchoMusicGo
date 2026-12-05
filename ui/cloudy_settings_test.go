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
	s.chooseAccent("#E5484D")
	if s.accentHex != "#E5484D" || savedAccent != "#E5484D" {
		t.Fatalf("强调色未保存：hex=%q saved=%q", s.accentHex, savedAccent)
	}
	if saves != 2 {
		t.Fatalf("保存次数 = %d, want 2", saves)
	}
}

// 首次运行（偏好为空）跟随系统，不再强制深色。
func TestAppearanceFirstRunFollowsSystem(t *testing.T) {
	s := newTestShell(ShellDeps{
		LoadAppearance: func() (string, string, error) { return "", "", nil },
	})
	if s.themeMode != 0 || s.themePick != 0 {
		t.Fatalf("首次运行应跟随系统：mode=%d pick=%d", s.themeMode, s.themePick)
	}
}

// 强调色偏好：空串=网易云红、cover、system、#RRGGBB；坏值回退默认。
func TestNormalizeAccentPref(t *testing.T) {
	cases := map[string]string{
		"":         "",
		"system":   accentSystem,
		"cover":    accentCover,
		"#D97757":  "#D97757",
		" #0071e3": "#0071e3",
		"red":      "",
		"#fff":     "",
	}
	for in, want := range cases {
		if got := normalizeAccentPref(in); got != want {
			t.Errorf("normalizeAccentPref(%q) = %q, want %q", in, got, want)
		}
	}
}

// Cloudy 的色板要有 8 色，再加桌面、封面、自定义。
func TestAccentChoicesMatchCloudy(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(func(c *ui.Context) {
		choices := s.accentChoices(c)
		if len(choices) != len(cloudyAccents)+3 {
			t.Fatalf("色点数 = %d, want %d", len(choices), len(cloudyAccents)+3)
		}
		if len(cloudyAccents) != 8 {
			t.Fatalf("固定色板 = %d 色, want 8", len(cloudyAccents))
		}
		last := choices[len(choices)-1]
		if !last.custom || last.label != "自定义" {
			t.Fatalf("最后一颗应是自定义色轮：%+v", last)
		}
	}, 400, 200)
	tt.Frame()
}

// 色板外的合法 hex 算自定义；预设（含大小写差异）不算。
func TestAccentIsCustom(t *testing.T) {
	cases := map[string]bool{
		"":        false,
		"system":  false,
		"cover":   false,
		"#D97757": false,
		"#d97757": false,
		"#123456": true,
	}
	for in, want := range cases {
		if got := accentIsCustom(in); got != want {
			t.Errorf("accentIsCustom(%q) = %v, want %v", in, got, want)
		}
	}
}

// 自定义取色盘能打开并渲染；关闭后不残留。
func TestAccentPickerOpens(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.accentOpen = true
	s.accentDraft = ui.Hex("#D97757")
	tt := ui.NewTester(ShellView(s), 900, 700)
	tt.Frame()
	if !tt.HasText("自定义主题色") {
		t.Fatalf("取色对话框未渲染：%q", tt.Texts())
	}
	s.closeAccentPicker()
	if s.accentOpen {
		t.Fatal("取色对话框未关闭")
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
