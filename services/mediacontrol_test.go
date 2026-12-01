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
}

func (f *fakeNowPlaying) Set(info mygo.NowPlayingInfo) { f.info, f.hasInfo = info, true }
func (f *fakeNowPlaying) OnCommand(fn func(cmd mygo.MediaCommand, position time.Duration)) func() {
	f.handler = fn
	return func() {}
}
func (f *fakeNowPlaying) Clear() { f.cleared = true }

func TestMediaControlSetTrack(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	s.SetTrack("晴天", "周杰伦", "叶惠美", 4*time.Minute+29*time.Second)
	if !b.hasInfo || b.info.Title != "晴天" || b.info.Artist != "周杰伦" || b.info.Album != "叶惠美" {
		t.Fatalf("info=%+v", b.info)
	}
	if b.info.Duration != 4*time.Minute+29*time.Second {
		t.Fatalf("duration=%v", b.info.Duration)
	}
	if b.info.Commands&mygo.MediaNext == 0 || b.info.Commands&mygo.MediaPrevious == 0 {
		t.Fatalf("commands 应含 next/prev: %v", b.info.Commands)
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
