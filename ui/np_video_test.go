package ui

// 播放页可选视频（动态封面 / KTV 背景）释放的回归：收起播放页或切走 cover/ktv
// 皮肤时必须关闭对应 VideoPlayer，否则解码循环会在后台一直跑。

import "testing"

func TestCloseNpVideosResetsState(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.npCoverVideo.key = "cover:1"
	s.npCoverVideo.urls = []string{"http://x/c.mp4"}
	s.npCoverVideo.fetched = true
	s.npCoverVideo.fetching = true
	coverGen := s.npCoverVideo.gen
	s.npKtvVideo.key = "ktv:1"
	s.npKtvVideo.urls = []string{"http://x/k.mp4"}
	s.npKtvVideo.fetched = true
	ktvGen := s.npKtvVideo.gen

	s.closeNpVideos()

	if s.npCoverVideo.key != "" || s.npCoverVideo.fetched || s.npCoverVideo.fetching || len(s.npCoverVideo.urls) != 0 {
		t.Fatalf("动态封面视频状态未清空: %+v", s.npCoverVideo)
	}
	if s.npCoverVideo.gen == coverGen {
		t.Fatal("动态封面 gen 应前进（作废在途拉取）")
	}
	if s.npKtvVideo.key != "" || s.npKtvVideo.fetched || len(s.npKtvVideo.urls) != 0 {
		t.Fatalf("KTV 视频状态未清空: %+v", s.npKtvVideo)
	}
	if s.npKtvVideo.gen == ktvGen {
		t.Fatal("KTV gen 应前进（作废在途拉取）")
	}
}

func TestCloseNowPlayingClosesNpVideos(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.npOpen = true
	s.npClosing = false
	s.npCoverVideo.key = "cover:1"
	s.npKtvVideo.key = "ktv:1"

	s.closeNowPlaying()

	if s.npCoverVideo.key != "" || s.npKtvVideo.key != "" {
		t.Fatalf("收起播放页应关闭动态封面/KTV 视频: cover=%q ktv=%q", s.npCoverVideo.key, s.npKtvVideo.key)
	}
}

func TestChooseNpSkinClosesVideosOnSwitch(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.npSkin = "cover"
	s.npSkinPick = npSkinIndex("cover")
	s.npCoverVideo.key = "cover:1"
	s.npKtvVideo.key = "ktv:1"

	s.chooseNpSkin("classic")

	if s.npCoverVideo.key != "" || s.npKtvVideo.key != "" {
		t.Fatalf("切走 cover/ktv 应关闭视频: cover=%q ktv=%q", s.npCoverVideo.key, s.npKtvVideo.key)
	}
	if s.npSkin != "classic" {
		t.Fatalf("皮肤未切换: %q", s.npSkin)
	}
}
