package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadPreferencesDefaultsWhenMissing(t *testing.T) {
	st := openTemp(t)
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.Volume != 1 || prefs.Quality != "standard" {
		t.Fatalf("缺省偏好不符: %+v", prefs)
	}
	if prefs.Theme != "" || prefs.LastPage != "" {
		t.Fatalf("可选字段应为空: %+v", prefs)
	}
}

func TestLoadPreferencesEmptyObjectUsesDefaults(t *testing.T) {
	st := openTemp(t)
	if err := os.WriteFile(filepath.Join(st.Dir(), PreferencesFile+".json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.Volume != 1 || prefs.Quality != "standard" {
		t.Fatalf("空对象应回落到缺省值: %+v", prefs)
	}
}

func TestPreferencesRoundTrip(t *testing.T) {
	st := openTemp(t)
	want := Preferences{Volume: 0.35, Quality: "flac", Theme: "dark", LastPage: "library"}
	if err := SavePreferences(st, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// 显式静音必须保留，不能被缺省值覆盖。
	muted := Preferences{Volume: 0, Quality: "higher"}
	if err := SavePreferences(st, muted); err != nil {
		t.Fatal(err)
	}
	got, err = LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.Volume != 0 {
		t.Fatalf("volume=0 被覆盖成 %v", got.Volume)
	}
}

func TestSavePreferencesClampsVolume(t *testing.T) {
	st := openTemp(t)
	if err := SavePreferences(st, Preferences{Volume: 3, Quality: "standard"}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.Volume != 1 {
		t.Fatalf("越界音量应收敛到 1，实际 %v", got.Volume)
	}
}

func TestPreferencesFileIsPublic(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 无 POSIX 权限语义")
	}
	st := openTemp(t)
	if err := SavePreferences(st, DefaultPreferences()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(st.Dir(), PreferencesFile+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Fatalf("偏好文件权限 = %o, want 644", perm)
	}
}

func TestPreferencesCorruptFileFails(t *testing.T) {
	st := openTemp(t)
	if err := os.WriteFile(filepath.Join(st.Dir(), PreferencesFile+".json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPreferences(st); err == nil {
		t.Fatal("损坏的偏好文件应报错，不能静默重置")
	}
}
