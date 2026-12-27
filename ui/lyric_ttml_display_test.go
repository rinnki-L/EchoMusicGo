package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 译文/音译在主歌词抽屉与桌面歌词都可显示（TTML 行带这两个字段时）。
func TestLyricTranslationRomanizationDisplay(t *testing.T) {
	fp := &fakePlayer{playing: true, pos: 10 * time.Second, dur: time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.player = fp
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 10 * time.Second, Text: "晴天", Translation: "Sunny", Romanization: "qing tian"},
	}}

	// 歌词抽屉。
	s.lyricsOpen = true
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, want := range []string{"晴天", "Sunny", "qing tian"} {
		if !tt.HasText(want) {
			t.Errorf("歌词抽屉缺少 %q；实际=%q", want, tt.Texts())
		}
	}

	// 桌面歌词。
	s.lyricsOpen = false
	tt2 := ui.NewTester(DesktopLyricsView(s), 640, 240)
	tt2.Frame()
	for _, want := range []string{"晴天", "Sunny", "qing tian"} {
		if !tt2.HasText(want) {
			t.Errorf("桌面歌词缺少 %q；实际=%q", want, tt2.Texts())
		}
	}
}
