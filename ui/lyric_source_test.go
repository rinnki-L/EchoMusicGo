package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func testCandidates() []LyricCandidate {
	return []LyricCandidate{
		{SourceID: "a", AccessKey: "ak", Title: "歌A", Artist: "歌手甲", SourceLabel: "官方推荐歌词", WordTimed: true, DurationMS: 200000, HasDuration: true},
		{SourceID: "b", AccessKey: "bk", Title: "歌B", Artist: "歌手乙", SourceLabel: "ugc", Scrollable: true},
	}
}

// shiftLyricDoc 平移行起始与逐字起始；offset=0 原样返回同一指针。
func TestShiftLyricDoc(t *testing.T) {
	raw := &LyricDoc{Lines: []LyricLine{
		{At: time.Second, Text: "a", Words: []LyricWord{{At: time.Second, Duration: time.Second, Text: "a"}}},
	}}
	shifted := shiftLyricDoc(raw, 500*time.Millisecond)
	if shifted.Lines[0].At != 1500*time.Millisecond {
		t.Fatalf("行起始未平移：%v", shifted.Lines[0].At)
	}
	if shifted.Lines[0].Words[0].At != 1500*time.Millisecond {
		t.Fatalf("逐字起始未平移：%v", shifted.Lines[0].Words[0].At)
	}
	if raw.Lines[0].At != time.Second {
		t.Fatalf("原始文档被改写：%v", raw.Lines[0].At)
	}
	if shiftLyricDoc(raw, 0) != raw {
		t.Fatal("offset=0 应返回原指针")
	}
}

func TestOpenLyricSourceNotPlaying(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.openLyricSource()
	if s.lyricSourceOpen {
		t.Fatal("未播放不应打开弹层")
	}
	if !strings.Contains(s.notice, "先播放") {
		t.Fatalf("应提示先播放：%q", s.notice)
	}
}

// 打开弹层→候选加载→默认选中第 0 条并预览→切换到第 1 条→应用，记住选择。
func TestLyricSourceLoadSelectApply(t *testing.T) {
	up := newUpdates()
	var savedSong, savedSource, savedKey string
	s := newTestShell(ShellDeps{
		Update: up.send,
		LyricCandidates: func(ctx context.Context, song domain.SearchSong) ([]LyricCandidate, error) {
			return testCandidates(), nil
		},
		FetchLyricCandidate: func(ctx context.Context, song domain.SearchSong, cand LyricCandidate) (*LyricDoc, error) {
			return &LyricDoc{Lines: []LyricLine{{At: 0, Text: "预览 " + cand.Title}}}, nil
		},
		LoadLyricChoice: func(songID string) (string, string, bool, error) { return "", "", false, nil },
		SaveLyricChoice: func(songID, sourceID, accessKey string) error {
			savedSong, savedSource, savedKey = songID, sourceID, accessKey
			return nil
		},
	})
	s.hasPlaying = true
	s.nowPlaying = song("42", "晴天")

	s.openLyricSource()
	flushUntil(t, up, func() bool {
		return s.lyricCandState == stateLoaded && s.lyricPreviewState == stateLoaded
	})
	if len(s.lyricCands) != 2 {
		t.Fatalf("候选数=%d", len(s.lyricCands))
	}
	if s.lyricSel != 0 || s.lyricPreview == nil || s.lyricPreview.Lines[0].Text != "预览 歌A" {
		t.Fatalf("默认选中/预览不符：sel=%d preview=%+v", s.lyricSel, s.lyricPreview)
	}

	s.selectLyricIndex(1)
	flushUntil(t, up, func() bool {
		return s.lyricPreviewState == stateLoaded && s.lyricPreview != nil &&
			s.lyricPreview.Lines[0].Text == "预览 歌B"
	})

	s.applySelectedLyric()
	if s.lyricSourceOpen {
		t.Fatal("应用后应关闭弹层")
	}
	if s.lyricsState != stateLoaded || s.lyricDoc == nil || s.lyricDoc.Lines[0].Text != "预览 歌B" {
		t.Fatalf("应用后歌词不符：state=%v doc=%+v", s.lyricsState, s.lyricDoc)
	}
	if savedSong != "42" || savedSource != "b" || savedKey != "bk" {
		t.Fatalf("记住的选择不符：%q %q %q", savedSong, savedSource, savedKey)
	}
}

// 记住的候选优先选中。
func TestPreferredCandidate(t *testing.T) {
	s := newTestShell(ShellDeps{
		LoadLyricChoice: func(songID string) (string, string, bool, error) {
			return "b", "bk", true, nil
		},
	})
	if got := s.preferredCandidate("1", testCandidates()); got != 1 {
		t.Fatalf("偏好候选下标=%d，期望 1", got)
	}
	// 记忆与候选不匹配时退回 0。
	s2 := newTestShell(ShellDeps{
		LoadLyricChoice: func(songID string) (string, string, bool, error) {
			return "zzz", "zzz", true, nil
		},
	})
	if got := s2.preferredCandidate("1", testCandidates()); got != 0 {
		t.Fatalf("不匹配应退回 0，实际 %d", got)
	}
}

// 弹层渲染候选与预览。
func TestLyricSourceDialogRenders(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		LyricCandidates: func(ctx context.Context, song domain.SearchSong) ([]LyricCandidate, error) {
			return testCandidates(), nil
		},
		FetchLyricCandidate: func(ctx context.Context, song domain.SearchSong, cand LyricCandidate) (*LyricDoc, error) {
			return &LyricDoc{Lines: []LyricLine{{At: 0, Text: "预览 " + cand.Title}}}, nil
		},
		LoadLyricChoice: func(songID string) (string, string, bool, error) { return "", "", false, nil },
	})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.openLyricSource()
	flushUntil(t, up, func() bool {
		return s.lyricCandState == stateLoaded && s.lyricPreviewState == stateLoaded
	})

	tt := ui.NewTester(ShellView(s), 1000, 720)
	tt.Frame()
	for _, want := range []string{"选择歌词", "歌A - 歌手甲", "歌词预览", "预览 歌A"} {
		if !tt.HasText(want) {
			t.Errorf("弹层缺少 %q；实际=%q", want, tt.Texts())
		}
	}
}

// 偏移调整落盘并重建显示文档；重置清零。
func TestLyricOffsetAdjustAndRebuild(t *testing.T) {
	var saved int64 = -999
	s := newTestShell(ShellDeps{
		SaveLyricOffset:  func(songID string, offsetMS int64) error { saved = offsetMS; return nil },
		ClearLyricOffset: func(songID string) error { saved = 0; return nil },
	})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.setRawLyrics("1", &LyricDoc{Lines: []LyricLine{{At: time.Second, Text: "a"}}})

	s.adjustLyricOffset(-500)
	if saved != -500 {
		t.Fatalf("保存偏移=%d，期望 -500", saved)
	}
	if s.lyricDoc.Lines[0].At != 500*time.Millisecond {
		t.Fatalf("重建后起始=%v，期望 500ms", s.lyricDoc.Lines[0].At)
	}

	s.resetLyricOffset()
	if saved != 0 {
		t.Fatalf("重置后保存值=%d", saved)
	}
	if s.lyricDoc.Lines[0].At != time.Second {
		t.Fatalf("重置后起始=%v，期望 1s", s.lyricDoc.Lines[0].At)
	}
}
