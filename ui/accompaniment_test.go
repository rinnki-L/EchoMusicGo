package ui

import (
	"context"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func accompanimentSong(has bool) domain.SearchSong {
	v := has
	return domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "1", Hash: "h", Title: "歌", HasAccompaniment: &v,
	}}
}

func TestAccompanimentAvailability(t *testing.T) {
	s := newTestShell(ShellDeps{
		PlayEffect: func(context.Context, domain.SearchSong, bool) error { return nil },
	})
	s.hasPlaying = true
	s.nowPlaying = accompanimentSong(true)
	if !s.accompanimentAvailable() {
		t.Fatal("明确支持伴奏时应显示切换")
	}
	s.nowPlaying = accompanimentSong(false)
	if s.accompanimentAvailable() {
		t.Fatal("明确不支持伴奏时不应显示切换")
	}
	s.nowPlaying = domain.SearchSong{SongSummary: domain.SongSummary{ID: "2", Title: "未知"}}
	if s.accompanimentAvailable() {
		t.Fatal("HasAccompaniment 未知时不应显示切换")
	}
	s.nowPlaying = accompanimentSong(true)
	s.deps.PlayEffect = nil
	if s.accompanimentAvailable() {
		t.Fatal("未接入 PlayEffect 时不应显示切换")
	}
}

func TestToggleAccompanimentCallsPlayEffect(t *testing.T) {
	var mu sync.Mutex
	var calls []bool
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		PlayEffect: func(_ context.Context, song domain.SearchSong, accompanied bool) error {
			mu.Lock()
			calls = append(calls, accompanied)
			mu.Unlock()
			return nil
		},
	})
	s.hasPlaying = true
	s.nowPlaying = accompanimentSong(true)
	s.playGen = 7

	s.toggleAccompaniment()
	up.flush(t, 3)
	mu.Lock()
	if len(calls) != 1 || !calls[0] {
		t.Fatalf("第一次切换应请求伴奏，calls=%v", calls)
	}
	mu.Unlock()
	if !s.accompaniment {
		t.Fatal("成功后应记录为伴奏")
	}

	// 切歌重置回原唱。
	s.beginPlay(accompanimentSong(true))
	if s.accompaniment {
		t.Fatal("切歌后伴奏状态应复位")
	}

	s.accompaniment = true
	s.toggleAccompaniment()
	up.flush(t, 3)
	mu.Lock()
	if len(calls) != 2 || calls[1] {
		t.Fatalf("第二次切换应请求原唱，calls=%v", calls)
	}
	mu.Unlock()
	if s.accompaniment {
		t.Fatal("切回原唱后状态应为 false")
	}
}

func TestToggleAccompanimentCancelledBySongChange(t *testing.T) {
	up := newUpdates()
	started := make(chan struct{})
	release := make(chan struct{})
	ctxErr := make(chan error, 1)
	s := newTestShell(ShellDeps{
		Update: up.send,
		PlayEffect: func(ctx context.Context, _ domain.SearchSong, _ bool) error {
			close(started)
			<-release
			ctxErr <- ctx.Err()
			return ctx.Err()
		},
	})
	s.hasPlaying = true
	s.nowPlaying = accompanimentSong(true)
	s.playGen = 7

	s.toggleAccompaniment()
	<-started
	s.beginPlay(accompanimentSong(true)) // 切歌：取消在途请求
	close(release)
	up.flush(t, 1)
	if err := <-ctxErr; err == nil {
		t.Fatal("切歌应取消在途伴奏请求")
	}
	if s.accompaniment || s.accompanimentBusy {
		t.Fatalf("旧请求不应改变状态: accompaniment=%v busy=%v", s.accompaniment, s.accompanimentBusy)
	}
}

func TestToggleAccompanimentCancelledByQueueAdvance(t *testing.T) {
	up := newUpdates()
	started := make(chan struct{})
	release := make(chan struct{})
	ctxErr := make(chan error, 1)
	s := newTestShell(ShellDeps{
		Update: up.send,
		PlayEffect: func(ctx context.Context, _ domain.SearchSong, _ bool) error {
			close(started)
			<-release
			ctxErr <- ctx.Err()
			return ctx.Err()
		},
	})
	first := accompanimentSong(true)
	second := accompanimentSong(true)
	second.ID = "2"
	second.Hash = "h2"
	s.queue = newLocalQueue(first, second)
	s.queue.SetIndex(0)
	s.hasPlaying = true
	s.nowPlaying = s.queue.Items()[0]
	s.playGen = 3

	s.toggleAccompaniment()
	<-started
	s.queue.SetIndex(1)
	s.syncQueueCurrent() // 自动续播：队列当前项变化
	close(release)
	up.flush(t, 1)
	if err := <-ctxErr; err == nil {
		t.Fatal("自动续播应取消在途伴奏请求")
	}
	if s.accompaniment || s.accompanimentBusy {
		t.Fatalf("旧请求不应改变状态: accompaniment=%v busy=%v", s.accompaniment, s.accompanimentBusy)
	}
}

func TestAccompanimentButtonRendersInPlayerBar(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		PlayEffect: func(context.Context, domain.SearchSong, bool) error {
			return nil
		},
	})
	s.hasPlaying = true
	s.nowPlaying = accompanimentSong(true)

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("原唱"); err != nil {
		t.Fatalf("播放栏未渲染伴奏切换：%v", err)
	}
	up.flush(t, 3)
	if !s.accompaniment {
		t.Fatal("点击播放栏切换后应进入伴奏态")
	}
}
