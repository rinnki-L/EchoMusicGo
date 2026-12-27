package store

import "testing"

// TestPreferencesLyricConvertRoundTrip 简繁档位经 UpdatePreferences 落盘后能读回。
func TestPreferencesLyricConvertRoundTrip(t *testing.T) {
	st := openTemp(t)
	if err := st.UpdatePreferences(func(p *Preferences) error {
		p.LyricConvert = "s2tw"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.LyricConvert != "s2tw" {
		t.Fatalf("LyricConvert=%q, want s2tw", got.LyricConvert)
	}
}

// TestPreferencesLyricConvertDefaultEmpty 老偏好缺该键时为空串（关闭）。
func TestPreferencesLyricConvertDefaultEmpty(t *testing.T) {
	st := openTemp(t)
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.LyricConvert != "" {
		t.Fatalf("缺省 LyricConvert 应为空串，实得 %q", prefs.LyricConvert)
	}
}
