package services

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
)

type fakeNowPlaying struct {
	info    mygo.NowPlayingInfo
	hasInfo bool
	handler func(mygo.MediaCommand, time.Duration)
	cleared bool

	// SetPlayback 记录最后写入的状态/进度。
	pbSet   bool
	pbState mygo.PlaybackState
	pbPos   time.Duration
}

func (f *fakeNowPlaying) Set(info mygo.NowPlayingInfo) { f.info, f.hasInfo = info, true }
func (f *fakeNowPlaying) SetPlayback(state mygo.PlaybackState, position time.Duration) {
	f.pbSet, f.pbState, f.pbPos = true, state, position
	// 与真实模块一致：SetPlayback 也更新 info 里的 State/Position。
	f.info.State, f.info.Position = state, position
}
func (f *fakeNowPlaying) OnCommand(fn func(cmd mygo.MediaCommand, position time.Duration)) func() {
	f.handler = fn
	return func() {}
}
func (f *fakeNowPlaying) Clear() { f.cleared = true; f.hasInfo = false }

func TestMediaControlSetTrack(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	s.SetTrack("晴天", "周杰伦", "叶惠美", 4*time.Minute+29*time.Second, nil)
	if !b.hasInfo || b.info.Title != "晴天" || b.info.Artist != "周杰伦" || b.info.Album != "叶惠美" {
		t.Fatalf("info=%+v", b.info)
	}
	if b.info.Duration != 4*time.Minute+29*time.Second {
		t.Fatalf("duration=%v", b.info.Duration)
	}
	if b.info.Commands&mygo.MediaNext == 0 || b.info.Commands&mygo.MediaPrevious == 0 {
		t.Fatalf("commands 应含 next/prev: %v", b.info.Commands)
	}
	// 新曲应显式带 State=Playing（不再依赖零值默认），这是暂停可恢复的前提。
	if b.info.State != mygo.PlaybackPlaying {
		t.Fatalf("state=%v, want PlaybackPlaying", b.info.State)
	}
}

// TestMediaControlSetPlayback 断言状态/进度被写入后端——这是「暂停后媒体键
// 无法恢复」根因修复的回归测试。
func TestMediaControlSetPlayback(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	s.SetTrack("歌", "手", "辑", 3*time.Minute, nil)

	s.SetPlaying(false, 42*time.Second)
	if !b.pbSet || b.pbState != mygo.PlaybackPaused || b.pbPos != 42*time.Second {
		t.Fatalf("暂停态未写入: set=%v state=%v pos=%v", b.pbSet, b.pbState, b.pbPos)
	}
	// 直接 SetPlayback 走枚举入口。
	s.SetPlayback(mygo.PlaybackPlaying, 100*time.Millisecond)
	if b.pbState != mygo.PlaybackPlaying || b.pbPos != 100*time.Millisecond {
		t.Fatalf("恢复态未写入: state=%v pos=%v", b.pbState, b.pbPos)
	}
}

// TestMediaControlSetArtwork 断言封面位图被贴上，并且未切歌时其余元数据保留。
func TestMediaControlSetArtwork(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	token := s.SetTrack("歌", "手", "辑", 3*time.Minute, nil)
	// SetArtwork 之前没有封面。
	if len(b.info.Artwork) != 0 {
		t.Fatalf("初始不应有封面")
	}
	png := []byte("\x89PNG\r\n\x1a\n fake cover bytes")
	if !s.SetArtwork(token, png) {
		t.Fatal("当前曲目的封面应接受")
	}
	if string(b.info.Artwork) != string(png) {
		t.Fatalf("封面未设置: %q", b.info.Artwork)
	}
	if b.info.Title != "歌" || b.info.Album != "辑" {
		t.Fatalf("贴封面不应丢元数据: %+v", b.info)
	}
}

// TestMediaControlSetArtworkIgnoredWithoutTrack 没有曲目信息时 SetArtwork 应忽略。
func TestMediaControlSetArtworkIgnoredWithoutTrack(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	if s.SetArtwork(1, []byte("x")) {
		t.Fatal("无曲目时 SetArtwork 应返回 false")
	}
	if b.hasInfo {
		t.Fatal("无曲目时不应 Set")
	}
}

func TestMediaControlClear(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	s.SetTrack("歌", "手", "辑", time.Minute, nil)
	s.Clear()
	if !b.cleared {
		t.Fatal("应调用后端 Clear")
	}
	// Clear 之后 SetArtwork 不应再生效（hasInfo 已清、令牌失效）。
	b.info = mygo.NowPlayingInfo{}
	if s.SetArtwork(1, []byte("x")) {
		t.Fatal("Clear 后 SetArtwork 应返回 false")
	}
	if len(b.info.Artwork) != 0 {
		t.Fatal("Clear 后 SetArtwork 应被忽略")
	}
}

func TestMediaControlCommandMapping(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	var got []string
	var gotPos time.Duration
	s.OnCommand(func(cmd string, pos time.Duration) { got = append(got, cmd); gotPos = pos })
	if b.handler == nil {
		t.Fatal("应注册 handler")
	}
	for _, c := range []struct {
		in   mygo.MediaCommand
		want string
	}{
		{mygo.MediaPlay, MediaCmdPlay},
		{mygo.MediaPause, MediaCmdPause},
		{mygo.MediaStop, MediaCmdStop},
		{mygo.MediaNext, MediaCmdNext},
		{mygo.MediaPrevious, MediaCmdPrevious},
		{mygo.MediaSeek, MediaCmdSeek},
	} {
		b.handler(c.in, 1500*time.Millisecond)
		if got[len(got)-1] != c.want {
			t.Fatalf("cmd %v -> %s want %s", c.in, got[len(got)-1], c.want)
		}
	}
	if gotPos != 1500*time.Millisecond {
		t.Fatalf("pos=%v", gotPos)
	}
}
