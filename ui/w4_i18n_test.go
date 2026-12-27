package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNormalizeLanguage(t *testing.T) {
	cases := map[string]string{
		"":         "zh",
		"zh":       "zh",
		"zh-CN":    "zh",
		"en":       "en",
		"EN":       "en",
		"english":  "en",
		"en-US":    "en",
		"français": "zh",
	}
	for in, want := range cases {
		if got := normalizeLanguage(in); got != want {
			t.Errorf("normalizeLanguage(%q) = %q, want %q", in, got, want)
		}
	}
	if languageIndex("en") != 1 || languageIndex("zh") != 0 {
		t.Fatal("languageIndex 映射错误")
	}
	if languageValue(1) != "en" || languageValue(0) != "zh" {
		t.Fatal("languageValue 映射错误")
	}
}

func TestTranslateAndFallback(t *testing.T) {
	if got := translate("zh", "设置"); got != "设置" {
		t.Fatalf("中文应原样返回: %q", got)
	}
	if got := translate("en", "设置"); got != "Settings" {
		t.Fatalf("英文翻译 = %q, want Settings", got)
	}
	const unknown = "这是一个没有英文翻译的文案"
	if got := translate("en", unknown); got != unknown {
		t.Fatalf("未覆盖文案应回退中文: %q", got)
	}
	if got := translate("", "播放"); got != "播放" {
		t.Fatalf("空语言应按中文: %q", got)
	}
}

func TestSetLanguagePersists(t *testing.T) {
	var saved []string
	s := newTestShell(ShellDeps{
		SaveLanguage: func(lang string) error {
			saved = append(saved, lang)
			return nil
		},
	})
	s.setLanguage(1)
	if s.language != "en" || s.languagePick != 1 {
		t.Fatalf("切换英文失败: lang=%q pick=%d", s.language, s.languagePick)
	}
	s.setLanguage(0)
	if s.language != "zh" || s.languagePick != 0 {
		t.Fatalf("切换中文失败: lang=%q pick=%d", s.language, s.languagePick)
	}
	if len(saved) != 2 || saved[0] != "en" || saved[1] != "zh" {
		t.Fatalf("保存序列 = %v", saved)
	}
}

func TestLanguageLoadedFromDeps(t *testing.T) {
	s := newTestShell(ShellDeps{
		LoadLanguage: func() (string, error) { return "en", nil },
	})
	if s.language != "en" || s.languagePick != 1 {
		t.Fatalf("启动语言未读取: lang=%q pick=%d", s.language, s.languagePick)
	}
	bad := newTestShell(ShellDeps{
		LoadLanguage: func() (string, error) { return "klingon", nil },
	})
	if bad.language != "zh" {
		t.Fatalf("未知语言应回退中文: %q", bad.language)
	}
}

func TestSettingsPageEnglish(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.language = "en"
	s.languagePick = 1
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 1200, 1200)
	tt.Frame()
	for _, want := range []string{"Settings", "Appearance", "Theme Center", "Language"} {
		if !tt.HasText(want) {
			t.Fatalf("英文设置页缺少 %q", want)
		}
	}
}

func TestSidebarEnglish(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.language = "en"
	tt := ui.NewTester(ShellView(s), 1100, 800)
	tt.Frame()
	for _, want := range []string{"For You", "Daily Recommendations", "Charts", "Personal FM"} {
		if !tt.HasText(want) {
			t.Fatalf("英文侧栏缺少 %q", want)
		}
	}
}
