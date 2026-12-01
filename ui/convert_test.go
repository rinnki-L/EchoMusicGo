package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestConvertTextAndChoose(t *testing.T) {
	var saved string
	s := newTestShell(ShellDeps{
		GetConvertProfile: func() (string, error) { return "s2t", nil },
		SetConvertProfile: func(p string) error { saved = p; return nil },
	})
	if s.convertProfile != "s2t" || s.convertPick != convertIndex("s2t") {
		t.Fatalf("初始 profile 不符: %q pick=%d", s.convertProfile, s.convertPick)
	}
	if got := s.convertText("因为你这里的群众"); got != "因為你這裡的群眾" {
		t.Fatalf("convertText=%q", got)
	}
	s.chooseConvertPick(convertIndex("t2s"))
	if saved != "t2s" || s.convertProfile != "t2s" {
		t.Fatalf("切换未保存: saved=%q profile=%q", saved, s.convertProfile)
	}
	s.chooseConvertPick(0) // 关闭
	if s.convertProfile != "" || saved != "" {
		t.Fatalf("关闭未生效: saved=%q profile=%q", saved, s.convertProfile)
	}
	if got := s.convertText("歌词"); got != "歌词" {
		t.Fatalf("关闭时应原样: %q", got)
	}
}

func TestSettingsShowsConvertSection(t *testing.T) {
	s := newTestShell(ShellDeps{GetConvertProfile: func() (string, error) { return "", nil }})
	s.page = pageSettings
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("简繁转换") || !tt.HasText("简→繁") {
		t.Fatal("设置页应显示简繁转换区块")
	}
}
