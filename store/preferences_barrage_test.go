package store

import (
	"os"
	"path/filepath"
	"testing"
)

// TestBarragePreferencesDefaultOff 钉住产品要求：弹幕默认关闭，外观参数
// 取上游 BarragePanel 默认档（不因为缺字段就变成 0/0）。
func TestBarragePreferencesDefaultOff(t *testing.T) {
	st := openTemp(t)
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.BarrageEnabled || prefs.BarrageMVEnabled {
		t.Fatalf("弹幕必须默认关闭：song=%v mv=%v", prefs.BarrageEnabled, prefs.BarrageMVEnabled)
	}
	if prefs.BarrageOpacity != 100 || prefs.BarrageSpeed != 1 || prefs.BarrageFontSize != 16 ||
		prefs.BarrageDensity != 2 || prefs.BarrageArea != 50 {
		t.Fatalf("默认外观不符：%+v", prefs)
	}
}

// TestBarragePreferencesRoundTrip 覆盖显式开启持久化与全部外观字段。
func TestBarragePreferencesRoundTrip(t *testing.T) {
	st := openTemp(t)
	err := st.UpdatePreferences(func(p *Preferences) error {
		p.BarrageEnabled = true
		p.BarrageMVEnabled = true
		p.BarrageOpacity = 55
		p.BarrageSpeed = 1.5
		p.BarrageFontSize = 22
		p.BarrageDensity = 3
		p.BarrageArea = 25
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !prefs.BarrageEnabled || !prefs.BarrageMVEnabled || prefs.BarrageOpacity != 55 ||
		prefs.BarrageSpeed != 1.5 || prefs.BarrageFontSize != 22 ||
		prefs.BarrageDensity != 3 || prefs.BarrageArea != 25 {
		t.Fatalf("round trip=%+v", prefs)
	}
}

// TestBarragePreferencesClamp 防止坏配置把滑杆值带到范围外。
func TestBarragePreferencesClamp(t *testing.T) {
	st := openTemp(t)
	raw := `{"barrage_enabled":true,"barrage_opacity":5,"barrage_speed":9,` +
		`"barrage_font_size":99,"barrage_density":0,"barrage_area":33}`
	if err := os.WriteFile(filepath.Join(st.Dir(), PreferencesFile+".json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !prefs.BarrageEnabled {
		t.Fatal("显式开启丢了")
	}
	if prefs.BarrageOpacity != 100 || prefs.BarrageSpeed != 1 || prefs.BarrageFontSize != 16 ||
		prefs.BarrageDensity != 2 || prefs.BarrageArea != 50 {
		t.Fatalf("越界值应回默认：%+v", prefs)
	}
}

// TestBarragePreferencesExplicitOff 确保显式 false 不会被当成缺省值覆盖。
func TestBarragePreferencesExplicitOff(t *testing.T) {
	st := openTemp(t)
	if err := st.UpdatePreferences(func(p *Preferences) error {
		p.BarrageEnabled = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdatePreferences(func(p *Preferences) error {
		p.BarrageEnabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.BarrageEnabled {
		t.Fatal("显式关闭未生效")
	}
}
