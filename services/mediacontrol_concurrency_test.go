package services

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// blockingBackend 模拟慢后端：第一次 Set 停住等待释放，之后记录调用顺序。
// 它不在阻塞期间持有自己的锁，方便暴露「服务层释放锁后才调用后端」的乱序。
type blockingBackend struct {
	mu         sync.Mutex
	info       mygo.NowPlayingInfo
	hasInfo    bool
	calls      []string
	blockSet   bool
	setEnter   chan struct{}
	setRelease chan struct{}
	pbState    mygo.PlaybackState
	pbPos      time.Duration
}

func newBlockingBackend() *blockingBackend {
	return &blockingBackend{
		blockSet:   true,
		setEnter:   make(chan struct{}),
		setRelease: make(chan struct{}),
	}
}

func (b *blockingBackend) Set(info mygo.NowPlayingInfo) {
	b.mu.Lock()
	block := b.blockSet
	if block {
		b.blockSet = false
	}
	b.mu.Unlock()
	if block {
		close(b.setEnter)
		<-b.setRelease
	}
	b.mu.Lock()
	b.info, b.hasInfo = info, true
	b.calls = append(b.calls, "set:"+info.Title)
	b.mu.Unlock()
}

func (b *blockingBackend) SetPlayback(state mygo.PlaybackState, position time.Duration) {
	b.mu.Lock()
	b.pbState, b.pbPos = state, position
	b.info.State, b.info.Position = state, position
	b.calls = append(b.calls, "playback")
	b.mu.Unlock()
}

func (b *blockingBackend) OnCommand(func(mygo.MediaCommand, time.Duration)) func() {
	return func() {}
}

func (b *blockingBackend) Clear() {
	b.mu.Lock()
	b.hasInfo = false
	b.calls = append(b.calls, "clear")
	b.mu.Unlock()
}

func (b *blockingBackend) snapshot() (mygo.NowPlayingInfo, []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.info, append([]string(nil), b.calls...)
}

// TestMediaControlSerializesSetTrack 保证慢的旧 SetTrack 不会在新 SetTrack 之后
// 落地覆盖新曲：服务层必须把 backend 调用串行化。
func TestMediaControlSerializesSetTrack(t *testing.T) {
	b := newBlockingBackend()
	s := NewMediaControlWith(b)

	oldDone := make(chan struct{})
	go func() {
		s.SetTrack("old", "手", "辑", time.Minute, nil)
		close(oldDone)
	}()
	<-b.setEnter

	newDone := make(chan struct{})
	go func() {
		s.SetTrack("new", "手", "辑", time.Minute, nil)
		close(newDone)
	}()
	select {
	case <-newDone:
		t.Fatal("第二个 SetTrack 不应在旧后端 Set 返回前完成")
	case <-time.After(150 * time.Millisecond):
	}
	close(b.setRelease)
	<-oldDone
	<-newDone

	info, calls := b.snapshot()
	if info.Title != "new" {
		t.Fatalf("最终标题=%q，旧 Set 不应覆盖新曲", info.Title)
	}
	if len(calls) != 2 || calls[0] != "set:old" || calls[1] != "set:new" {
		t.Fatalf("后端调用顺序=%v，应为 old→new", calls)
	}
}

// TestMediaControlSerializesSetPlayback 保证旧曲的 SetPlayback 不会抢在新曲
// SetTrack 之前/之后乱序落地，最终状态应与调用顺序一致。
func TestMediaControlSerializesSetPlayback(t *testing.T) {
	b := newBlockingBackend()
	s := NewMediaControlWith(b)

	oldDone := make(chan struct{})
	go func() {
		s.SetTrack("old", "手", "辑", time.Minute, nil)
		close(oldDone)
	}()
	<-b.setEnter

	pbDone := make(chan struct{})
	go func() {
		s.SetPlayback(mygo.PlaybackPaused, 42*time.Second)
		close(pbDone)
	}()
	select {
	case <-pbDone:
		t.Fatal("SetPlayback 不应在旧 SetTrack 的后端 Set 返回前完成")
	case <-time.After(150 * time.Millisecond):
	}
	close(b.setRelease)
	<-oldDone
	<-pbDone

	info, _ := b.snapshot()
	if info.Title != "old" || info.State != mygo.PlaybackPaused || info.Position != 42*time.Second {
		t.Fatalf("最终状态不符: %+v", info)
	}
}

// TestMediaControlArtworkTokenRejectsStale 验证切歌后旧封面令牌不能落地。
func TestMediaControlArtworkTokenRejectsStale(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	oldToken := s.SetTrack("旧曲", "手", "辑", time.Minute, nil)
	newToken := s.SetTrack("新曲", "手", "辑", time.Minute, nil)
	if oldToken == newToken || oldToken == 0 || newToken == 0 {
		t.Fatalf("曲目令牌应递增且非零: old=%d new=%d", oldToken, newToken)
	}
	if s.SetArtwork(oldToken, []byte("old-cover")) {
		t.Fatal("旧曲封面令牌不应被接受")
	}
	if len(b.info.Artwork) != 0 {
		t.Fatal("旧封面不应贴到新曲")
	}
	if !s.SetArtwork(newToken, []byte("new-cover")) {
		t.Fatal("当前曲封面应被接受")
	}
	if string(b.info.Artwork) != "new-cover" || b.info.Title != "新曲" {
		t.Fatalf("新封面/元数据不符: %+v", b.info)
	}
}

// TestMediaControlSetPlayingFalseMapsStopped 对齐 MyGo syncLocked：位置 0 或
// 到曲末的非播放态是 Stopped，中间位置才是 Paused。
func TestMediaControlSetPlayingFalseMapsStopped(t *testing.T) {
	b := &fakeNowPlaying{}
	s := NewMediaControlWith(b)
	s.SetTrack("歌", "手", "辑", 3*time.Minute, nil)

	s.SetPlaying(false, 0)
	if b.pbState != mygo.PlaybackStopped {
		t.Fatalf("位置 0 应为 Stopped，得 %v", b.pbState)
	}
	s.SetPlaying(false, 42*time.Second)
	if b.pbState != mygo.PlaybackPaused {
		t.Fatalf("中间位置应为 Paused，得 %v", b.pbState)
	}
	s.SetPlaying(false, 3*time.Minute)
	if b.pbState != mygo.PlaybackStopped {
		t.Fatalf("曲末应为 Stopped，得 %v", b.pbState)
	}
	s.SetPlaying(true, 42*time.Second)
	if b.pbState != mygo.PlaybackPlaying {
		t.Fatalf("播放态应为 Playing，得 %v", b.pbState)
	}
}
