package store

import "testing"

// 歌词吸附默认开；显式关闭后能持久化读回。
func TestLyricSnapPreference(t *testing.T) {
	st := openTemp(t)
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !prefs.LyricSnap {
		t.Fatal("默认歌词吸附应为开")
	}

	if err := st.UpdatePreferences(func(p *Preferences) error {
		p.LyricSnap = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.LyricSnap {
		t.Fatal("关闭后读回应为 false")
	}
}
