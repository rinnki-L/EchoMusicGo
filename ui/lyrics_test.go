package ui

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func testLyricDoc() *LyricDoc {
	return &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "第一行"},
		{At: 10 * time.Second, Text: "第二行"},
		{At: 20 * time.Second, Text: "第三行"},
	}}
}

func TestCurrentLyricLine(t *testing.T) {
	s := newTestShell(ShellDeps{})

	// 未加载 / 空文档
	if _, _, ok := s.CurrentLyricLine(0); ok {
		t.Fatal("未加载时不应有当前行")
	}
	s.lyricDoc = &LyricDoc{}
	if _, _, ok := s.CurrentLyricLine(0); ok {
		t.Fatal("空文档不应有当前行")
	}

	s.lyricDoc = testLyricDoc()
	cases := []struct {
		pos        time.Duration
		line, next string
	}{
		{0, "第一行", "第二行"},
		{5 * time.Second, "第一行", "第二行"},
		{10 * time.Second, "第二行", "第三行"},
		{19 * time.Second, "第二行", "第三行"},
		{20 * time.Second, "第三行", ""},
		{3 * time.Minute, "第三行", ""},
	}
	for _, c := range cases {
		line, next, ok := s.CurrentLyricLine(c.pos)
		if !ok || line != c.line || next != c.next {
			t.Errorf("CurrentLyricLine(%v) = %q, %q, %v；want %q, %q, true",
				c.pos, line, next, ok, c.line, c.next)
		}
	}
}

func TestLyricsDiscardStaleResponse(t *testing.T) {
	s := newTestShell(ShellDeps{})
	first := song("1", "一")
	second := song("2", "二")

	old := s.beginLyrics(first)
	newer := s.beginLyrics(second)
	s.applyLyrics(old, first, &LyricDoc{Lines: []LyricLine{{Text: "旧歌词"}}}, nil)
	if s.lyricDoc != nil || s.lyricsState != stateLoading {
		t.Fatalf("旧响应不应生效：doc=%+v state=%v", s.lyricDoc, s.lyricsState)
	}
	s.applyLyrics(newer, second, &LyricDoc{Lines: []LyricLine{{Text: "新歌词"}}}, nil)
	if s.lyricsState != stateLoaded || s.lyricDoc == nil ||
		s.lyricDoc.Lines[0].Text != "新歌词" {
		t.Fatalf("新响应未生效：state=%v doc=%+v", s.lyricsState, s.lyricDoc)
	}
}

func TestLyricsEmptyDocKeepsReason(t *testing.T) {
	s := newTestShell(ShellDeps{})
	target := song("9", "空白曲")
	gen := s.beginLyrics(target)
	s.applyLyrics(gen, target, &LyricDoc{}, nil)
	if s.lyricsState != stateEmpty {
		t.Fatalf("空文档应进入 empty：%v", s.lyricsState)
	}
	if !strings.Contains(s.lyricsErr, "空白曲") || !strings.Contains(s.lyricsErr, "没有可用歌词") {
		t.Fatalf("空态文案应含曲名与原因：%q", s.lyricsErr)
	}
}

func TestEnsureLyricsNotPlaying(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.ensureLyrics()
	if s.lyricsState != stateEmpty || !strings.Contains(s.lyricsErr, "先播放") {
		t.Fatalf("未播放时应给出下一步：state=%v err=%q", s.lyricsState, s.lyricsErr)
	}
}

func waitApplied(t *testing.T, ch <-chan struct{}, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatalf("等待第 %d 次 update 超时", i+1)
		}
	}
}

func TestEnsureLyricsLoadsOncePerSong(t *testing.T) {
	applied := make(chan struct{}, 16)
	var calls int32
	var lastID string

	s := NewShell(ShellDeps{
		Update: func(fn func()) { fn(); applied <- struct{}{} },
		Lyrics: func(ctx context.Context, x domain.SearchSong) (*LyricDoc, error) {
			atomic.AddInt32(&calls, 1)
			lastID = x.ID
			return &LyricDoc{Lines: []LyricLine{{At: 0, Text: x.Title}}}, nil
		},
	})
	s.hasPlaying = true
	s.nowPlaying = song("1", "一")

	s.ensureLyrics()
	waitApplied(t, applied, 2) // refresh + apply
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("首次加载调用 %d 次, want 1", got)
	}
	if lastID != "1" || s.lyricsState != stateLoaded || s.lyricDoc == nil {
		t.Fatalf("加载结果：lastID=%q state=%v doc=%+v", lastID, s.lyricsState, s.lyricDoc)
	}

	// 同一曲目重复调用不再打网络。
	s.ensureLyrics()
	time.Sleep(20 * time.Millisecond)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("同曲目重复 ensure 应跳过，实际 %d 次", got)
	}

	// 换歌后按新曲目重新加载。
	s.nowPlaying = song("2", "二")
	s.ensureLyrics()
	waitApplied(t, applied, 2)
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("换歌后应重新加载，实际 %d 次", got)
	}
	if lastID != "2" || s.lyricDoc == nil || s.lyricDoc.Lines[0].Text != "二" {
		t.Fatalf("换歌结果：lastID=%q doc=%+v", lastID, s.lyricDoc)
	}
}

func TestLyricsPanelRendersTimedDoc(t *testing.T) {
	fp := &fakePlayer{playing: true, pos: 12 * time.Second, dur: time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsOpen = true
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = testLyricDoc()

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	for _, want := range []string{"歌词 · 晴天", "第一行", "第二行", "第三行", "当前行随播放进度高亮"} {
		if !tt.HasText(want) {
			t.Errorf("歌词面板缺少 %q", want)
		}
	}
}

func TestLyricsPanelKeepsUnavailableCopy(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsOpen = true
	s.lyricsSongID = "1"
	s.lyricsState = stateUnavailable
	s.lyricsErr = "未接入歌词服务"

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("未接入歌词服务") {
		t.Fatal("未接入歌词服务时面板文案丢失")
	}
}
