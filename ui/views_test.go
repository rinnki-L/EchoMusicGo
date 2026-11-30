package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMiniViewSmoke(t *testing.T) {
	fp := &fakePlayer{playing: true, pos: 10 * time.Second, dur: 3 * time.Minute}
	q := newLocalQueue(song("1", "晴天"))
	mains := 0
	s := newTestShell(ShellDeps{
		Queue:    q,
		Player:   fp,
		ShowMain: func() { mains++ },
	})

	tt := ui.NewTester(MiniView(s), 380, 140)
	tt.Frame()
	if !tt.HasText("晴天") {
		t.Fatal("迷你播放器未显示曲名")
	}
	if !tt.HasText("0:10 / 3:00") {
		t.Fatal("迷你播放器未显示进度")
	}

	// 点「主界面」回主窗口（标题不挂点击，否则那一块拖不动窗口）。
	if err := tt.Click("主界面"); err != nil {
		t.Fatalf("点击主界面失败: %v", err)
	}
	if mains != 1 {
		t.Fatalf("点主界面应调用 ShowMain：%d", mains)
	}

	// 播放/暂停按钮。
	if err := tt.Click("暂停"); err != nil {
		t.Fatalf("点击暂停失败: %v", err)
	}
	if fp.playing {
		t.Fatal("点暂停后应停止播放")
	}
}

func TestMiniViewWithoutPlayback(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(MiniView(s), 380, 140)
	tt.Frame()
	if !tt.HasText("未在播放") {
		t.Fatal("空闲迷你播放器应显示「未在播放」")
	}
}

func TestDesktopLyricsViewSmoke(t *testing.T) {
	fp := &fakePlayer{playing: true, pos: 12 * time.Second, dur: 3 * time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = testLyricDoc()

	tt := ui.NewTester(DesktopLyricsView(s), 800, 120)
	tt.Frame()
	if !tt.HasText("第二行") {
		t.Fatal("桌面歌词未显示当前行")
	}
	if !tt.HasText("第三行") {
		t.Fatal("桌面歌词未显示下一行")
	}

	line, next, ok := s.CurrentLyricLine(fp.pos)
	if !ok || line != "第二行" || next != "第三行" {
		t.Fatalf("CurrentLyricLine = %q, %q, %v", line, next, ok)
	}
}

func TestDesktopLyricsViewIdle(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(DesktopLyricsView(s), 800, 120)
	tt.Frame()
	if !tt.HasText("未在播放") {
		t.Fatal("未播放时桌面歌词应显示简短状态")
	}
	if tt.HasText("暂无数据") {
		t.Fatal("不应出现「暂无数据」")
	}
}
