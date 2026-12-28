package store

import "testing"

// 显式 0ms 淡变必须落盘并原样读回；缺键才用 nil 表示「未设置」。
func TestPreferencesPlaybackFadeDurationExplicitZero(t *testing.T) {
	st := openTemp(t)
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.PlaybackFadeDurationMS != nil {
		t.Fatalf("未写入时应为 nil，实际 %v", *prefs.PlaybackFadeDurationMS)
	}
	if err := st.UpdatePreferences(func(p *Preferences) error {
		zero := 0
		p.PlaybackFadeDurationMS = &zero
		p.PlaybackFadeCurve = "linear"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlaybackFadeDurationMS == nil {
		t.Fatal("显式 0ms 落盘后读回为 nil")
	}
	if *got.PlaybackFadeDurationMS != 0 {
		t.Fatalf("PlaybackFadeDurationMS=%d want 0", *got.PlaybackFadeDurationMS)
	}
	if got.PlaybackFadeCurve != "linear" {
		t.Fatalf("curve=%q", got.PlaybackFadeCurve)
	}
}
