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

// wordTimedDoc 是一份带逐字片段的文档：第 0 行三词、第 1 行无片段。
func wordTimedDoc() *LyricDoc {
	return &LyricDoc{Lines: []LyricLine{
		{
			At:   10 * time.Second,
			Text: "晴天 的 故事",
			Words: []LyricWord{
				{At: 10 * time.Second, Duration: 500 * time.Millisecond, Text: "晴天 "},
				{At: 10500 * time.Millisecond, Duration: 500 * time.Millisecond, Text: "的 "},
				{At: 11 * time.Second, Duration: 500 * time.Millisecond, Text: "故事"},
			},
		},
		{At: 20 * time.Second, Text: "纯 LRC 行"},
	}}
}

// lyricWordProgress 是纯函数：给定 position 返回该行已唱的片段数。
func TestLyricWordProgress(t *testing.T) {
	line := wordTimedDoc().Lines[0]
	cases := []struct {
		pos  time.Duration
		want int
	}{
		{0, 0},
		{9 * time.Second, 0},
		{10 * time.Second, 1},
		{10499 * time.Millisecond, 1},
		{10500 * time.Millisecond, 2},
		{11 * time.Second, 3},
		{3 * time.Minute, 3},
	}
	for _, c := range cases {
		if got := lyricWordProgress(line, c.pos); got != c.want {
			t.Errorf("lyricWordProgress(%v)=%d，期望 %d", c.pos, got, c.want)
		}
	}

	// 没有逐字数据：恒为 0，调用方退回整行。
	if got := lyricWordProgress(LyricLine{At: 0, Text: "整行"}, 5*time.Second); got != 0 {
		t.Fatalf("无片段行 progress=%d，期望 0", got)
	}
	if got := lyricWordProgress(LyricLine{}, 0); got != 0 {
		t.Fatalf("空行 progress=%d，期望 0", got)
	}
}

// lyricLineSpans 把当前行拆成「已唱/未唱」两段，两者拼回必须等于整行。
func TestLyricLineSpans(t *testing.T) {
	line := wordTimedDoc().Lines[0]
	cases := []struct {
		pos          time.Duration
		sung, unsung string
	}{
		{0, "", "晴天 的 故事"},
		{10 * time.Second, "晴天 ", "的 故事"},
		{10500 * time.Millisecond, "晴天 的 ", "故事"},
		{11 * time.Second, "晴天 的 故事", ""},
	}
	for _, c := range cases {
		sung, unsung := lyricLineSpans(line, c.pos)
		if sung != c.sung || unsung != c.unsung {
			t.Errorf("lyricLineSpans(%v)=(%q,%q)，期望 (%q,%q)",
				c.pos, sung, unsung, c.sung, c.unsung)
		}
		if sung+unsung != line.Text {
			t.Errorf("(%v) 拼接后 %q 不等于整行 %q", c.pos, sung+unsung, line.Text)
		}
	}

	// 没有逐字数据：整行算已唱，不产生空行/错位。
	sung, unsung := lyricLineSpans(wordTimedDoc().Lines[1], 25*time.Second)
	if sung != "纯 LRC 行" || unsung != "" {
		t.Fatalf("纯 LRC 行 spans=(%q,%q)", sung, unsung)
	}
}

// lyricLineIndexAt 是选行纯函数，独立于 Shell 状态。
func TestLyricLineIndexAt(t *testing.T) {
	lines := wordTimedDoc().Lines
	if got := lyricLineIndexAt(nil, 0); got != -1 {
		t.Fatalf("空文档 index=%d，期望 -1", got)
	}
	cases := []struct {
		pos  time.Duration
		want int
	}{
		{0, 0},
		{10 * time.Second, 0},
		{19999 * time.Millisecond, 0},
		{20 * time.Second, 1},
		{time.Hour, 1},
	}
	for _, c := range cases {
		if got := lyricLineIndexAt(lines, c.pos); got != c.want {
			t.Errorf("lyricLineIndexAt(%v)=%d，期望 %d", c.pos, got, c.want)
		}
	}
}

// CurrentLyricHighlight 把逐字高亮接线暴露成可测的纯查询：歌词面板与
// 桌面歌词都读它，测试也钉它（避免只靠渲染文本判断高亮是否生效）。
func TestCurrentLyricHighlight(t *testing.T) {
	s := newTestShell(ShellDeps{})

	if _, _, _, ok := s.CurrentLyricHighlight(0); ok {
		t.Fatal("未加载时不应有高亮")
	}

	s.lyricDoc = wordTimedDoc()
	cases := []struct {
		pos          time.Duration
		sung, unsung string
		hasWords     bool
	}{
		{0, "", "晴天 的 故事", true},
		{10 * time.Second, "晴天 ", "的 故事", true},
		{10500 * time.Millisecond, "晴天 的 ", "故事", true},
		{20 * time.Second, "纯 LRC 行", "", false},
	}
	for _, c := range cases {
		sung, unsung, hasWords, ok := s.CurrentLyricHighlight(c.pos)
		if !ok || sung != c.sung || unsung != c.unsung || hasWords != c.hasWords {
			t.Errorf("CurrentLyricHighlight(%v)=(%q,%q,words=%v,%v)，期望 (%q,%q,words=%v,true)",
				c.pos, sung, unsung, hasWords, ok, c.sung, c.unsung, c.hasWords)
		}
	}
}

// 逐字文档在面板里按进度只高亮已唱的字；未唱部分仍完整渲染，不缺字。
func TestLyricsPanelHighlightsWordProgress(t *testing.T) {
	fp := &fakePlayer{playing: true, pos: 10500 * time.Millisecond, dur: time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsOpen = true
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = wordTimedDoc()

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	// 富文本按 span 拆开渲染，"晴天 的 " 与 "故事" 各自成段，但整行文本
	// 必须仍可读（HasText 匹配任意片段）。
	for _, want := range []string{"晴天 ", "故事", "纯 LRC 行"} {
		if !tt.HasText(want) {
			t.Errorf("逐字歌词缺少片段 %q；实际文本=%q", want, tt.Texts())
		}
	}
}

// 纯 LRC 文档仍走整行高亮路径，不因新增逐字分支变成空行。
func TestLyricsPanelPureLRCStillRenders(t *testing.T) {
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
	for _, want := range []string{"第一行", "第二行", "第三行"} {
		if !tt.HasText(want) {
			t.Errorf("纯 LRC 面板缺少 %q", want)
		}
	}
}

// 桌面歌词视图同样按逐字进度着色，且不丢字。
func TestDesktopLyricsWordProgress(t *testing.T) {
	fp := &fakePlayer{playing: true, pos: 10500 * time.Millisecond, dur: time.Minute}
	s := newTestShell(ShellDeps{Player: fp})
	s.hasPlaying = true
	s.nowPlaying = song("1", "晴天")
	s.lyricsSongID = "1"
	s.lyricsState = stateLoaded
	s.lyricDoc = wordTimedDoc()

	tt := ui.NewTester(DesktopLyricsView(s), 640, 240)
	tt.Frame()
	for _, want := range []string{"晴天 ", "故事", "纯 LRC 行"} {
		if !tt.HasText(want) {
			t.Errorf("桌面歌词缺少片段 %q；实际文本=%q", want, tt.Texts())
		}
	}
}
