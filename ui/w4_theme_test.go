package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestThemePresetsApplyAndPersist(t *testing.T) {
	var savedTheme, savedAccent string
	saves := 0
	s := newTestShell(ShellDeps{
		SaveAppearance: func(theme, accent string) error {
			saves++
			savedTheme, savedAccent = theme, accent
			return nil
		},
	})
	var midnight themePreset
	for _, p := range themePresets {
		if p.key == "midnight" {
			midnight = p
		}
	}
	if midnight.key == "" {
		t.Fatal("midnight 预设缺失")
	}
	s.applyThemePreset(midnight)
	if s.themeMode != 2 || s.themePick != 2 {
		t.Fatalf("暗色预设未应用: mode=%d pick=%d", s.themeMode, s.themePick)
	}
	if s.accentHex != "#3D7BD9" {
		t.Fatalf("强调色 = %q, want #3D7BD9", s.accentHex)
	}
	if saves != 1 || savedTheme != "dark" || savedAccent != "#3D7BD9" {
		t.Fatalf("保存参数 = %q/%q saves=%d", savedTheme, savedAccent, saves)
	}
	if !s.themePresetActive(midnight) {
		t.Fatal("应用后预设应处于选中态")
	}
	// 只改亮暗不改强调色时不应误判为同一个预设。
	s.themeMode = 1
	if s.themePresetActive(midnight) {
		t.Fatal("亮暗不一致时不应选中")
	}
}

func TestThemePresetCoverage(t *testing.T) {
	if len(themePresets) < 4 {
		t.Fatalf("内置主题太少: %d", len(themePresets))
	}
	seen := map[string]bool{}
	for _, p := range themePresets {
		if p.key == "" || p.name == "" {
			t.Fatalf("预设缺 key/name: %+v", p)
		}
		if seen[p.key] {
			t.Fatalf("预设 key 重复: %q", p.key)
		}
		seen[p.key] = true
		if p.accent != "" && parseAccent(p.accent).A == 0 {
			t.Fatalf("预设 %q 的强调色非法: %q", p.key, p.accent)
		}
		switch normalizeThemeMode(p.theme) {
		case 0, 1, 2:
		default:
			t.Fatalf("预设 %q 主题非法: %q", p.key, p.theme)
		}
	}
}

func TestLoadThemeBackgroundFile(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 12, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 12; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 30), B: 80, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "wall paper.png")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	bmp, err := loadThemeBackgroundFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := bmp.Size(); w != 12 || h != 8 {
		t.Fatalf("背景尺寸 = %dx%d, want 12x8", w, h)
	}

	bad := filepath.Join(t.TempDir(), "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadThemeBackgroundFile(bad); err == nil {
		t.Fatal("坏图片应报错")
	}

	huge := filepath.Join(t.TempDir(), "huge.png")
	file, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(64<<20 + 1); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	if _, err := loadThemeBackgroundFile(huge); err == nil {
		t.Fatal("超大背景应在读取前拒绝")
	}
}

func TestThemeSurfaceOnlyTranslucentWithBackground(t *testing.T) {
	s := newTestShell(ShellDeps{})
	base := ui.RGBA(20, 30, 40, 255)
	if got := s.themeSurface(base); got != base {
		t.Fatalf("无背景时表面色应不变: %+v", got)
	}
	s.themeBg = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	got := s.themeSurface(base)
	if got.A >= 255 {
		t.Fatalf("有背景时表面色应半透明，alpha=%d", got.A)
	}
}

func TestThemeBackgroundBadPathLoadsOnce(t *testing.T) {
	s := newTestShell(ShellDeps{})
	bad := filepath.Join(t.TempDir(), "missing.png")
	s.themeBgPath = bad
	if !s.themeBackgroundNeedsLoad(bad) {
		t.Fatal("首次遇到坏路径应尝试加载")
	}
	// 模拟第一次解码失败后的状态：路径已尝试、错误已记录。
	s.themeBgAttemptedPath = bad
	s.themeBgErr = "文件不存在"
	gen := s.themeBgGen
	s.ensureThemeBackground()
	if s.themeBgLoading || s.themeBgGen != gen {
		t.Fatalf("坏路径不应每帧重试: loading=%v gen=%d->%d", s.themeBgLoading, gen, s.themeBgGen)
	}
	if !s.themeBackgroundNeedsLoad(filepath.Join(t.TempDir(), "other.png")) {
		t.Fatal("换一条新路径应允许尝试")
	}
	// 显式重试才清掉失败记录并重新开始。
	s.retryThemeBackground()
	if s.themeBgAttemptedPath != bad || !s.themeBgLoading {
		t.Fatalf("显式重试未重新开始: attempted=%q loading=%v", s.themeBgAttemptedPath, s.themeBgLoading)
	}
}

func TestThemeBackgroundPrecheckLimits(t *testing.T) {
	huge := filepath.Join(t.TempDir(), "huge.png")
	f, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(themeBackgroundMaxBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := loadThemeBackgroundFile(huge); err == nil || !strings.Contains(err.Error(), "过大") {
		t.Fatalf("超大文件应在读取前拒绝: %v", err)
	}

	// 直接校验尺寸上限的判定函数逻辑（用 fake 尺寸避免真的生成巨图）。
	if err := validateThemeBackgroundDimensions(image.Config{Width: themeBackgroundMaxSide + 1, Height: 8}); err == nil {
		t.Fatal("边长超限应拒绝")
	}
	if err := validateThemeBackgroundDimensions(image.Config{Width: 9000, Height: 9000}); err == nil {
		t.Fatal("像素总量超限应拒绝")
	}
	if err := validateThemeBackgroundDimensions(image.Config{Width: 800, Height: 600}); err != nil {
		t.Fatalf("正常尺寸不应拒绝: %v", err)
	}
}

func TestThemeCenterEnglishLabels(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings
	s.language = langEnglish
	tt := ui.NewTester(ShellView(s), 1200, 1200)
	tt.Frame()
	for _, want := range []string{"Theme Center", "Theme presets", "Classic Red", "Custom background", "Choose Image"} {
		if !tt.HasText(want) {
			t.Fatalf("英文主题中心缺少 %q", want)
		}
	}
}

func TestThemeCenterRendersInSettings(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 1200, 1200)
	tt.Frame()
	if !tt.HasText("主题中心") {
		t.Fatal("设置页缺少主题中心")
	}
	if !tt.HasText("经典红") {
		t.Fatal("主题中心缺少内置预设")
	}
	if !tt.HasText("自定义背景") {
		t.Fatal("主题中心缺少自定义背景入口")
	}
}
