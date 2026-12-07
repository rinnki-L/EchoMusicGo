package ui

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"probe/domain"
)

// restoredPlayer 模拟「启动恢复刚完成、播放器还没装载音源」的状态：
// HasSource 为 false 时，Play() 像 player.Player 对 inner==nil 一样是静默无操作。
type restoredPlayer struct {
	loaded   bool
	playing  bool
	playCall int
	pos      time.Duration
}

func (p *restoredPlayer) Play() {
	p.playCall++
	if p.loaded { // 未装载音源时 Play 不生效，与真实播放器一致
		p.playing = true
	}
}
func (p *restoredPlayer) Pause()                  { p.playing = false }
func (p *restoredPlayer) Stop()                   { p.playing = false }
func (p *restoredPlayer) Playing() bool           { return p.playing }
func (p *restoredPlayer) SetVolume(float64)       {}
func (p *restoredPlayer) Position() time.Duration { return p.pos }
func (p *restoredPlayer) Duration() time.Duration { return 0 }
func (p *restoredPlayer) Seek(t time.Duration)    { p.pos = t }
func (p *restoredPlayer) HasSource() bool         { return p.loaded }

// 恢复出来的曲目（界面 hasPlaying=true，但播放器未装载音源）按空格/播放键时，
// 必须走一次完整的取址 + Open + Play，而不是对未装载的播放器直接 Play()（无效）。
func TestTogglePlayAfterRestoreLoadsSource(t *testing.T) {
	q := newLocalQueue(song("1", "一"), song("2", "二"))
	q.SetIndex(0)
	p := &restoredPlayer{} // 尚未装载音源
	var playCalls int32
	played := make(chan struct{}, 1)
	deps := ShellDeps{
		Queue:  q,
		Player: p,
		Play: func(context.Context, domain.SearchSong) error {
			atomic.AddInt32(&playCalls, 1)
			p.loaded = true // 真实 deps.Play 会 Open 并 Play
			p.playing = true
			played <- struct{}{}
			return nil
		},
		Update: func(fn func()) { fn() },
	}
	s := newTestShell(deps)
	if !s.hasPlaying {
		t.Fatal("恢复后界面应已有当前曲（hasPlaying=true）")
	}

	s.togglePlay() // 模拟按空格/点播放键

	select {
	case <-played:
	case <-time.After(2 * time.Second):
		t.Fatal("等待播放回调超时")
	}
	if got := atomic.LoadInt32(&playCalls); got != 1 {
		t.Fatalf("恢复后首次播放应触发一次取址播放，实际 %d 次", got)
	}
	if p.playCall != 0 {
		t.Fatalf("未装载音源时不应直接调用 Player.Play（无效），实际调用 %d 次", p.playCall)
	}
}

// 已装载音源的正常暂停态：按播放键应直接 Player.Play()，不再重复取址。
func TestTogglePlayResumesLoadedSource(t *testing.T) {
	q := newLocalQueue(song("1", "一"))
	q.SetIndex(0)
	p := &restoredPlayer{loaded: true}
	var playCalls int32
	deps := ShellDeps{
		Queue:  q,
		Player: p,
		Play: func(context.Context, domain.SearchSong) error {
			atomic.AddInt32(&playCalls, 1)
			return nil
		},
	}
	s := newTestShell(deps)

	s.togglePlay()

	if atomic.LoadInt32(&playCalls) != 0 {
		t.Fatal("已装载音源时按播放键不应重新取址")
	}
	if p.playCall != 1 || !p.playing {
		t.Fatalf("已装载音源应直接 Player.Play 恢复播放: playCall=%d playing=%v", p.playCall, p.playing)
	}
}

// ResumeRestored 供「上次在播放」的自动续播：尚未装载音源时启动取址播放。
func TestResumeRestoredStartsPlayback(t *testing.T) {
	q := newLocalQueue(song("1", "一"))
	q.SetIndex(0)
	p := &restoredPlayer{}
	var playCalls int32
	played := make(chan struct{}, 1)
	deps := ShellDeps{
		Queue:  q,
		Player: p,
		Play: func(context.Context, domain.SearchSong) error {
			atomic.AddInt32(&playCalls, 1)
			p.loaded = true
			p.playing = true
			played <- struct{}{}
			return nil
		},
		Update: func(fn func()) { fn() },
	}
	s := newTestShell(deps)

	s.ResumeRestored()

	select {
	case <-played:
	case <-time.After(2 * time.Second):
		t.Fatal("等待自动续播回调超时")
	}
	if atomic.LoadInt32(&playCalls) != 1 {
		t.Fatalf("ResumeRestored 应触发一次取址播放，实际 %d 次", playCalls)
	}
}

// 已装载音源时 ResumeRestored 不应重复取址（避免二次 Open）。
func TestResumeRestoredNoopWhenLoaded(t *testing.T) {
	q := newLocalQueue(song("1", "一"))
	q.SetIndex(0)
	p := &restoredPlayer{loaded: true}
	var playCalls int32
	s := newTestShell(ShellDeps{
		Queue:  q,
		Player: p,
		Play: func(context.Context, domain.SearchSong) error {
			atomic.AddInt32(&playCalls, 1)
			return nil
		},
	})
	s.ResumeRestored()
	if atomic.LoadInt32(&playCalls) != 0 {
		t.Fatal("已装载音源时 ResumeRestored 不应重新取址")
	}
}
