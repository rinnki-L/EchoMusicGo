package main

import "testing"

func TestLyricLockMenuLabel(t *testing.T) {
	if got := lyricLockMenuLabel(false); got != "锁定桌面歌词" {
		t.Fatalf("未锁定文案 = %q", got)
	}
	if got := lyricLockMenuLabel(true); got != "解锁桌面歌词" {
		t.Fatalf("锁定文案 = %q", got)
	}
}
