package main

import (
	"testing"

	"probe/store"
)

func TestDecideClose(t *testing.T) {
	cases := []struct {
		name string
		pref bool
		want closeAction
	}{
		{"开启关闭到托盘：隐藏窗口", true, closeToTray},
		{"关闭关闭到托盘：退出应用", false, closeQuit},
	}
	for _, c := range cases {
		if got := decideClose(c.pref); got != c.want {
			t.Errorf("%s: decideClose(%v) = %v, want %v", c.name, c.pref, got, c.want)
		}
	}
}

// 默认行为必须是「关主窗留在托盘」：偏好缺省值 true 时走隐藏。
func TestDecideCloseDefaultHides(t *testing.T) {
	if !store.DefaultPreferences().CloseToTray {
		t.Fatal("store 的缺省偏好必须开启关闭到托盘")
	}
	if got := decideClose(store.DefaultPreferences().CloseToTray); got != closeToTray {
		t.Fatalf("默认偏好应隐藏到托盘，得到 %v", got)
	}
}

// 没有托盘就不能隐藏到托盘：偏好开着也必须退出，否则窗口无处可寻。
func TestEffectiveCloseToTray(t *testing.T) {
	cases := []struct {
		name          string
		pref          bool
		trayAvailable bool
		want          bool
	}{
		{"偏好开 + 有托盘", true, true, true},
		{"偏好开 + 无托盘", true, false, false},
		{"偏好关 + 有托盘", false, true, false},
		{"偏好关 + 无托盘", false, false, false},
	}
	for _, c := range cases {
		if got := effectiveCloseToTray(c.pref, c.trayAvailable); got != c.want {
			t.Errorf("%s: effectiveCloseToTray(%v,%v) = %v, want %v",
				c.name, c.pref, c.trayAvailable, got, c.want)
		}
	}
}

func TestCloseActionString(t *testing.T) {
	if closeToTray.String() != "hide-to-tray" {
		t.Errorf("closeToTray.String() = %q", closeToTray.String())
	}
	if closeQuit.String() != "quit" {
		t.Errorf("closeQuit.String() = %q", closeQuit.String())
	}
	if closeAction(99).String() != "unknown" {
		t.Errorf("未知动作应报 unknown，得到 %q", closeAction(99).String())
	}
}
