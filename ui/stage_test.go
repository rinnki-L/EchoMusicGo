package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestStageWordLight(t *testing.T) {
	const at = 5 * time.Second
	const dur = 500 * time.Millisecond
	cases := []struct {
		pos  time.Duration
		want float32
	}{
		{4 * time.Second, 0},
		{5 * time.Second, 0},
		{5250 * time.Millisecond, 0.5},
		{5500 * time.Millisecond, 1},
		{9 * time.Second, 1},
	}
	for _, c := range cases {
		if got := stageWordLight(at, dur, c.pos); got != c.want {
			t.Errorf("stageWordLight(%v) = %v, want %v", c.pos, got, c.want)
		}
	}
	// 没有时长的片段：唱到即整段点亮。
	if got := stageWordLight(at, 0, at); got != 1 {
		t.Errorf("零时长 = %v, want 1", got)
	}
}

func TestStageMetaLine(t *testing.T) {
	cases := []struct {
		text, title, artist string
		want                bool
	}{
		{"晴天 - 周杰伦", "晴天", "周杰伦", true},
		{"词：周杰伦", "晴天", "周杰伦", true},
		{"作曲: 周杰伦", "晴天", "周杰伦", true},
		{"制作人：某某", "晴天", "周杰伦", true},
		{"晴天", "晴天", "周杰伦", true},
		{"故事的小黄花", "晴天", "周杰伦", false},
		{"词不达意", "晴天", "周杰伦", false},
		{"曲终人散", "晴天", "周杰伦", false},
		{"从出生那年就飘着", "晴天", "周杰伦", false},
	}
	for _, c := range cases {
		if got := stageMetaLine(c.text, c.title, c.artist); got != c.want {
			t.Errorf("stageMetaLine(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestStageViewShowsLyricsAndCloses(t *testing.T) {
	fp := &fakePlayer{playing: true, pos: 15 * time.Second, dur: 3 * time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.stageOpen = true
	s.stageOpenedAt = time.Now()
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "晴天 - 歌手"},
		{At: 0, Text: "词：某某"},
		{At: 10 * time.Second, Text: "故事的小黄花"},
		{At: 20 * time.Second, Text: "从出生那年就飘着"},
	}}

	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()

	// 当前行与下一行都在舞台上；制作信息行不应出现。
	if !tt.HasText("故事的小黄花") {
		t.Fatal("舞台未显示当前歌词行")
	}
	if !tt.HasText("从出生那年就飘着") {
		t.Fatal("舞台未显示下一行歌词")
	}
	if tt.HasText("词：某某") {
		t.Fatal("舞台不应显示制作信息行")
	}
	if !tt.HasText("晴天") {
		t.Fatal("舞台未显示曲名")
	}

	// 收起按钮回到外壳。
	if err := tt.Click("收起播放页"); err != nil {
		t.Fatalf("点击收起播放页失败: %v", err)
	}
	if s.stageOpen {
		t.Fatal("点收起后舞台应关闭")
	}
}

func TestPlayerBarOpensStage(t *testing.T) {
	fp := &fakePlayer{playing: true, pos: 0, dur: 3 * time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")

	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if err := tt.Click("打开播放页"); err != nil {
		t.Fatalf("点击播放栏曲目信息失败: %v", err)
	}
	if !s.stageOpen {
		t.Fatal("点播放栏曲目信息应打开舞台")
	}
}
