package store

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPreferencesEQRoundTrip EQ 字段经 UpdatePreferences 落盘后能原样读回。
func TestPreferencesEQRoundTrip(t *testing.T) {
	st := openTemp(t)
	wantGains := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	if err := st.UpdatePreferences(func(p *Preferences) error {
		p.EQEnabled = true
		p.EQBypass = true
		p.EQPreamp = 3.5
		p.EQGains = append([]float64(nil), wantGains...)
		p.EQPreset = "rock"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !got.EQEnabled || !got.EQBypass {
		t.Fatalf("EQ 开关未保留: %+v", got)
	}
	if got.EQPreamp != 3.5 {
		t.Fatalf("EQ 前级 = %v, want 3.5", got.EQPreamp)
	}
	if got.EQPreset != "rock" {
		t.Fatalf("EQ 预设 = %q, want rock", got.EQPreset)
	}
	if len(got.EQGains) != len(wantGains) {
		t.Fatalf("EQ 增益长度 = %d, want %d", len(got.EQGains), len(wantGains))
	}
	for i := range wantGains {
		if got.EQGains[i] != wantGains[i] {
			t.Fatalf("EQ 增益[%d] = %v, want %v", i, got.EQGains[i], wantGains[i])
		}
	}
}

// TestPreferencesEQClampOnLoad 越界的前级/增益在读取时被收敛到合法范围。
func TestPreferencesEQClampOnLoad(t *testing.T) {
	st := openTemp(t)
	raw := `{"volume":1,"quality":"standard","play_mode":"sequence",
		"eq_gains":[99,-99,0,0,0,0,0,0,0,0],"eq_preamp":100}`
	if err := os.WriteFile(filepath.Join(st.Dir(), PreferencesFile+".json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.EQPreamp != 12 {
		t.Fatalf("前级越界未收敛: %v", prefs.EQPreamp)
	}
	if len(prefs.EQGains) != 10 || prefs.EQGains[0] != 12 || prefs.EQGains[1] != -12 {
		t.Fatalf("增益越界未收敛: %v", prefs.EQGains)
	}
}

// TestPreferencesEQDefaults 老文件没有 EQ 键时为零值（关闭、无增益）。
func TestPreferencesEQDefaults(t *testing.T) {
	st := openTemp(t)
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.EQEnabled || prefs.EQBypass || len(prefs.EQGains) != 0 {
		t.Fatalf("缺省 EQ 应为关闭且无增益: %+v", prefs)
	}
}
