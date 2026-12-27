package store

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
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
	if prefs.Theme != "" {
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
	want := Preferences{Volume: 0.35, Quality: "flac", Theme: "dark", PlayMode: "shuffle", NpScene: 6, NpStageStyle: 2, NpSparks: true, GlassOff: true, MotionLevel: 1, FontFamily: "Noto Sans CJK SC", PlaylistSort: 2, DesktopLyricSize: 36, LyricSkin: "gold", PlaybackResume: true, PlaybackFade: true, ThemeBackground: "/home/me/wall paper.png", Language: "en", ShortcutOverrides: map[string]string{"toggle_play": "Ctrl+空格"}, BarrageEnabled: true, BarrageMVEnabled: true, BarrageOpacity: 55, BarrageSpeed: 1.5, BarrageFontSize: 22, BarrageDensity: 3, BarrageArea: 25}
	if err := SavePreferences(st, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// 显式静音必须保留，不能被缺省值覆盖。
	muted := Preferences{Volume: 0, Quality: "higher", PlayMode: "loop"}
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
	if got.Volume != maxVolume {
		t.Fatalf("越界音量应收敛到 %v（150%% 上限），实际 %v", maxVolume, got.Volume)
	}

	// 增强区间（100%～150%）内的音量应原样保留，不被压回 1。
	if err := SavePreferences(st, Preferences{Volume: 1.25, Quality: "standard"}); err != nil {
		t.Fatal(err)
	}
	got, err = LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.Volume != 1.25 {
		t.Fatalf("增强音量 1.25 应保留，实际 %v", got.Volume)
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

// 关闭到托盘默认关闭：首次关窗由主窗询问用户，未选择前不应偷偷留在托盘。
// 旧版本偏好文件缺少这两个键时同样按关闭处理。
func TestCloseToTrayDefaultsOff(t *testing.T) {
	st := openTemp(t)
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.CloseToTray || prefs.CloseChoiceMade {
		t.Fatalf("缺省偏好应关闭且未做过选择，得到 %+v", prefs)
	}

	// 模拟旧版本写出的文件：只有音量与音质。
	legacy := `{"volume":0.5,"quality":"higher"}`
	if err := os.WriteFile(filepath.Join(st.Dir(), PreferencesFile+".json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	prefs, err = LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.CloseToTray || prefs.CloseChoiceMade {
		t.Fatalf("旧偏好文件缺键时应回落关闭，得到 %+v", prefs)
	}
	if prefs.Volume != 0.5 || prefs.Quality != "higher" {
		t.Fatalf("旧字段读取错误: %+v", prefs)
	}
}

func TestCloseChoiceRoundTrip(t *testing.T) {
	st := openTemp(t)
	prefs := DefaultPreferences()
	prefs.CloseToTray = true
	prefs.CloseChoiceMade = true
	if err := SavePreferences(st, prefs); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !got.CloseToTray || !got.CloseChoiceMade {
		t.Fatalf("关窗选择未持久化: %+v", got)
	}
}

// 显式关掉必须持久化：重启后仍是关，不能被缺省值盖回来。
func TestCloseToTrayRoundTrip(t *testing.T) {
	st := openTemp(t)
	prefs := DefaultPreferences()
	prefs.CloseToTray = false
	if err := SavePreferences(st, prefs); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(st.Dir(), PreferencesFile+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"close_to_tray":false`) {
		t.Fatalf("显式 false 必须写进文件（不能用 omitempty 省掉），实际 %s", raw)
	}

	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.CloseToTray {
		t.Fatalf("显式关闭被缺省值覆盖: %+v", got)
	}

	// 再打开一次，确认能往返。
	got.CloseToTray = true
	if err := SavePreferences(st, got); err != nil {
		t.Fatal(err)
	}
	again, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !again.CloseToTray {
		t.Fatalf("重新开启后读取失败: %+v", again)
	}
}

// 其他字段的保存不能顺手把关闭到托盘改回缺省值。
func TestSavePreferencesKeepsCloseToTray(t *testing.T) {
	st := openTemp(t)
	prefs := DefaultPreferences()
	prefs.CloseToTray = false
	if err := SavePreferences(st, prefs); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Volume = 0.2
	if err := SavePreferences(st, loaded); err != nil {
		t.Fatal(err)
	}
	final, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if final.CloseToTray || final.Volume != 0.2 {
		t.Fatalf("保存音量时改动了关闭到托盘: %+v", final)
	}
}

// 播放模式默认顺序播放：老版本偏好文件没有这个键时也不能变成非法值。
func TestPlayModeDefaultsToSequence(t *testing.T) {
	st := openTemp(t)
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.PlayMode != PlayModeSequence {
		t.Fatalf("缺省播放模式 = %q, want %q", prefs.PlayMode, PlayModeSequence)
	}

	legacy := `{"volume":0.5,"quality":"higher","close_to_tray":true}`
	if err := os.WriteFile(filepath.Join(st.Dir(), PreferencesFile+".json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	prefs, err = LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.PlayMode != PlayModeSequence {
		t.Fatalf("旧偏好缺键时应回落顺序: %q", prefs.PlayMode)
	}
}

// 四种模式都要能往返；非法值读出来收敛成顺序播放。
func TestPlayModeRoundTrip(t *testing.T) {
	st := openTemp(t)
	for _, mode := range []string{PlayModeLoop, PlayModeSingle, PlayModeShuffle, PlayModeSequence} {
		prefs := DefaultPreferences()
		prefs.PlayMode = mode
		if err := SavePreferences(st, prefs); err != nil {
			t.Fatal(err)
		}
		got, err := LoadPreferences(st)
		if err != nil {
			t.Fatal(err)
		}
		if got.PlayMode != mode {
			t.Fatalf("模式 %q 往返后 = %q", mode, got.PlayMode)
		}
	}

	bad := DefaultPreferences()
	bad.PlayMode = "nonsense"
	if err := SavePreferences(st, bad); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlayMode != PlayModeSequence {
		t.Fatalf("非法模式应写成顺序播放: %q", got.PlayMode)
	}

	raw, err := os.ReadFile(filepath.Join(st.Dir(), PreferencesFile+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"play_mode":"sequence"`) {
		t.Fatalf("播放模式必须写进文件（不能用 omitempty 省掉），实际 %s", raw)
	}
}

// 改其他偏好不能顺手把播放模式改回缺省值。
func TestSavePreferencesKeepsPlayMode(t *testing.T) {
	st := openTemp(t)
	prefs := DefaultPreferences()
	prefs.PlayMode = PlayModeShuffle
	if err := SavePreferences(st, prefs); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Volume = 0.3
	if err := SavePreferences(st, loaded); err != nil {
		t.Fatal(err)
	}
	final, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if final.PlayMode != PlayModeShuffle || final.Volume != 0.3 {
		t.Fatalf("保存音量时改动了播放模式: %+v", final)
	}
}

func TestNormalizePlayModeStore(t *testing.T) {
	cases := map[string]string{
		"loop": PlayModeLoop, "single": PlayModeSingle,
		"shuffle": PlayModeShuffle, "sequence": PlayModeSequence,
		"": PlayModeSequence, "SHUFFLE": PlayModeShuffle, " Shuffle ": PlayModeShuffle,
		"x": PlayModeSequence,
	}
	for in, want := range cases {
		if got := NormalizePlayMode(in); got != want {
			t.Errorf("NormalizePlayMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGlobalShortcutPreferencesRoundTrip(t *testing.T) {
	st := openTemp(t)
	prefs := DefaultPreferences()
	prefs.GlobalShortcutsEnabled = false
	prefs.GlobalShortcutOverrides = map[string]string{"toggle_play": "Ctrl+Alt+Space"}
	if err := SavePreferences(st, prefs); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.GlobalShortcutsEnabled || got.GlobalShortcutOverrides["toggle_play"] != "Ctrl+Alt+Space" {
		t.Fatalf("全局快捷键未往返: %+v", got)
	}
}

func TestDesktopLyricWindowSizeClamped(t *testing.T) {
	st := openTemp(t)
	prefs := DefaultPreferences()
	prefs.DesktopLyricWidth = 10
	prefs.DesktopLyricHeight = 9999
	if err := SavePreferences(st, prefs); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.DesktopLyricWidth != 360 || got.DesktopLyricHeight != 600 {
		t.Fatalf("尺寸未收敛: %dx%d", got.DesktopLyricWidth, got.DesktopLyricHeight)
	}
}

func TestDesktopLyricWindowSizeAndLock(t *testing.T) {
	st := openTemp(t)
	prefs := DefaultPreferences()
	prefs.DesktopLyricX = 120
	prefs.DesktopLyricY = 240
	prefs.DesktopLyricWidth = 1000
	prefs.DesktopLyricHeight = 260
	prefs.DesktopLyricLocked = true
	if err := SavePreferences(st, prefs); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.DesktopLyricX != 120 || got.DesktopLyricY != 240 ||
		got.DesktopLyricWidth != 1000 || got.DesktopLyricHeight != 260 || !got.DesktopLyricLocked {
		t.Fatalf("位置/尺寸/锁定未读回: %+v", got)
	}
}

func TestGlassOpacityDefaultAndClamp(t *testing.T) {
	st := openTemp(t)
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.GlassOpacity != 60 {
		t.Fatalf("默认透明度 = %d, want 60", got.GlassOpacity)
	}
	got.GlassOpacity = 999
	if err := SavePreferences(st, got); err != nil {
		t.Fatal(err)
	}
	back, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if back.GlassOpacity != 100 {
		t.Fatalf("越界透明度未收敛: %d", back.GlassOpacity)
	}
}

func TestGlassOpacityMigratesFromGlassOff(t *testing.T) {
	st := openTemp(t)
	// 旧文件只有 glass_off=true，没有 glass_opacity。
	if err := st.Write(PreferencesFile, map[string]any{"glass_off": true}, false); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.GlassOpacity != 0 {
		t.Fatalf("旧 glass_off 未迁移成 0: %d", got.GlassOpacity)
	}
}

// 用户协议同意标记的持久化往返（首次启动弹协议的判定依据）。
func TestPreferencesUserAgreementRoundTrip(t *testing.T) {
	st := openTemp(t)
	if err := SavePreferences(st, Preferences{Volume: 1, Quality: "standard", UserAgreementAccepted: true}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !got.UserAgreementAccepted {
		t.Fatal("UserAgreementAccepted 应持久化为 true")
	}
	// 新偏好默认为 false（未同意）。
	if DefaultPreferences().UserAgreementAccepted {
		t.Fatal("默认应为未同意（false）")
	}
}

// 布局自定义字段的持久化往返（播放栏顺序/隐藏、侧栏顺序/折叠）。
func TestPreferencesLayoutRoundTrip(t *testing.T) {
	st := openTemp(t)
	src := Preferences{
		Volume: 1, Quality: "standard",
		PlayerBarOrder:      []string{"queue", "mode", "info"},
		PlayerBarHidden:     []string{"info"},
		SidebarGroupOrder:   []string{"saved", "nav", "mine"},
		SidebarNavCollapsed: true,
	}
	if err := SavePreferences(st, src); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.PlayerBarOrder, src.PlayerBarOrder) {
		t.Fatalf("PlayerBarOrder = %v，想要 %v", got.PlayerBarOrder, src.PlayerBarOrder)
	}
	if !reflect.DeepEqual(got.PlayerBarHidden, src.PlayerBarHidden) {
		t.Fatalf("PlayerBarHidden = %v，想要 %v", got.PlayerBarHidden, src.PlayerBarHidden)
	}
	if !reflect.DeepEqual(got.SidebarGroupOrder, src.SidebarGroupOrder) {
		t.Fatalf("SidebarGroupOrder = %v，想要 %v", got.SidebarGroupOrder, src.SidebarGroupOrder)
	}
	if !got.SidebarNavCollapsed {
		t.Fatal("SidebarNavCollapsed 应为 true")
	}
}
