package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"
)

// wavBytes 造一段 8kHz/单声道/16-bit PCM 的最小合法 WAV，供解码链路测试。
func wavBytes(frames int) []byte {
	const rate, channels, bits = 8000, 1, 16
	data := make([]byte, frames*channels*bits/8)
	for i := 0; i < frames; i++ {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(int16(i*97%30000)))
	}
	buf := make([]byte, 44+len(data))
	copy(buf, "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+len(data)))
	copy(buf[8:], "WAVE")
	copy(buf[12:], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:], channels)
	binary.LittleEndian.PutUint32(buf[24:], rate)
	binary.LittleEndian.PutUint32(buf[28:], rate*channels*bits/8)
	binary.LittleEndian.PutUint16(buf[32:], channels*bits/8)
	binary.LittleEndian.PutUint16(buf[34:], bits)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(len(data)))
	copy(buf[44:], data)
	return buf
}

func hasPreload(p *Player) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.preload != nil
}

func TestPlayerOpenEmptySource(t *testing.T) {
	p := New()
	if err := p.Open(context.Background(), Source{}); !errors.Is(err, errSourceEmpty) {
		t.Fatalf("Open(空 source) = %v，想要 errSourceEmpty", err)
	}
}

func TestPlayerOpenSupersededWhileBlocked(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	oldSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(started) })
		<-release
		http.ServeContent(w, r, "old.wav", time.Time{}, bytes.NewReader(wavBytes(4000)))
	}))
	defer oldSrv.Close()
	newSrv, _ := newRangeServer(t, wavBytes(4000))

	p := New()
	p.startPlayback = func() {}
	defer p.Close()

	oldErr := make(chan error, 1)
	go func() {
		oldErr <- p.Open(context.Background(), Source{URL: oldSrv.URL + "/old"})
	}()
	<-started
	if err := p.Open(context.Background(), Source{URL: newSrv.URL + "/new"}); err != nil {
		t.Fatalf("新请求 Open: %v", err)
	}
	want := newSrv.URL + "/new"
	if got := p.Source().URL; got != want {
		t.Fatalf("新请求后 Source=%q want %q", got, want)
	}
	close(release)
	if err := <-oldErr; !errors.Is(err, errOpenSuperseded) {
		t.Fatalf("旧 Open 应被取代，实际 %v", err)
	}
	if got := p.Source().URL; got != want {
		t.Fatalf("旧 Open 迟到后不应覆盖新源: %q want %q", got, want)
	}
}

func TestPlayerOpenFallsBackToBackup(t *testing.T) {
	good, log := newRangeServer(t, wavBytes(4000))
	bad := httptest.NewServer(http.NotFoundHandler())
	defer bad.Close()

	p := New()
	p.startPlayback = func() {}
	src := Source{URL: bad.URL + "/primary", Backup: []string{good.URL + "/backup"}}
	if err := p.Open(context.Background(), src); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer p.Close()

	if p.Source().URL != src.URL {
		t.Fatalf("Source().URL = %q，想要主 URL（保留原 source 语义）", p.Source().URL)
	}
	if p.Duration() <= 0 {
		t.Fatalf("Duration = %v，相关回退后的音源没有解出来", p.Duration())
	}
	if ranges, _ := log.snapshot(); len(ranges) == 0 {
		t.Fatal("备份 URL 没收到请求")
	}
}

func TestPreloadThenOpenReusesFirstBlock(t *testing.T) {
	srv, log := newRangeServer(t, wavBytes(2000))
	p := New()
	p.startPlayback = func() {}
	ctx := context.Background()
	src := Source{URL: srv.URL + "/song"}
	defer p.Close()

	if err := p.Preload(ctx, src); err != nil {
		t.Fatalf("Preload: %v", err)
	}
	if !hasPreload(p) {
		t.Fatal("Preload 后没有留下预取结果")
	}
	ranges, _ := log.snapshot()
	if len(ranges) != 1 {
		t.Fatalf("Preload 请求数 = %d，想要 1（探测即首块）", len(ranges))
	}

	if err := p.Open(ctx, src); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if hasPreload(p) {
		t.Fatal("Open 命中后应消费掉预取结果")
	}
	after, _ := log.snapshot()
	if len(after) != len(ranges) {
		t.Fatalf("命中预取后仍重复下载首块：请求 %v → %v", ranges, after)
	}
	if p.Source().URL != src.URL {
		t.Fatalf("Source().URL = %q", p.Source().URL)
	}
}

func TestPreloadKeepsOnlyLatest(t *testing.T) {
	data := wavBytes(2000)
	var mu sync.Mutex
	counts := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		counts[r.URL.Path]++
		mu.Unlock()
		http.ServeContent(w, r, "test.wav", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()
	hits := func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return counts[path]
	}

	p := New()
	p.startPlayback = func() {}
	ctx := context.Background()
	srcA := Source{URL: srv.URL + "/a"}
	srcB := Source{URL: srv.URL + "/b"}
	defer p.Close()

	if err := p.Preload(ctx, srcA); err != nil {
		t.Fatalf("Preload A: %v", err)
	}
	if err := p.Preload(ctx, srcB); err != nil {
		t.Fatalf("Preload B: %v", err)
	}
	if hits("/a") != 1 || hits("/b") != 1 {
		t.Fatalf("两次 Preload 请求数 = a:%d b:%d，想要各 1", hits("/a"), hits("/b"))
	}

	// A 的预取已被 B 覆盖：Open A 只能重新探测。
	if err := p.Open(ctx, srcA); err != nil {
		t.Fatalf("Open A: %v", err)
	}
	if got := hits("/a"); got != 2 {
		t.Fatalf("Open A 后 a 请求数 = %d，想要 2（重新探测一次）", got)
	}
	// B 的预取仍在：Open B 不再发请求。
	if err := p.Open(ctx, srcB); err != nil {
		t.Fatalf("Open B: %v", err)
	}
	if got := hits("/b"); got != 1 {
		t.Fatalf("Open B 后 b 请求数 = %d，想要 1（命中预取）", got)
	}
}

func TestPreloadBufferedServer(t *testing.T) {
	data := wavBytes(2000)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(data)
	}))
	defer srv.Close()

	p := New()
	p.startPlayback = func() {}
	defer p.Close()
	src := Source{URL: srv.URL}
	if err := p.Preload(context.Background(), src); err != nil {
		t.Fatalf("Preload: %v", err)
	}
	if err := p.Open(context.Background(), src); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("请求数 = %d，想要 1（预取已整首缓冲，Open 命中）", got)
	}
	if p.Duration() <= 0 {
		t.Fatalf("Duration = %v", p.Duration())
	}
}

func TestResolveNext(t *testing.T) {
	ctx := context.Background()
	src := Source{URL: "http://example.invalid/x"}
	boom := errors.New("boom")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	tests := []struct {
		name    string
		ctx     context.Context
		next    NextFunc
		wantOK  bool
		wantErr error
		wantSrc bool
	}{
		{name: "nil", next: nil},
		{name: "end of queue", next: func(context.Context) (Source, bool, error) { return Source{}, false, nil }},
		{name: "error", next: func(context.Context) (Source, bool, error) { return Source{}, false, boom }, wantErr: boom},
		{name: "ok", next: func(context.Context) (Source, bool, error) { return src, true, nil }, wantOK: true, wantSrc: true},
		{name: "empty source", next: func(context.Context) (Source, bool, error) { return Source{}, true, nil }, wantErr: errSourceEmpty},
		{name: "cancelled ctx", ctx: cancelled, next: func(context.Context) (Source, bool, error) { return src, true, nil }, wantErr: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := ctx
			if tt.ctx != nil {
				c = tt.ctx
			}
			got, ok, err := resolveNext(c, tt.next)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v，想要 %v", ok, tt.wantOK)
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v，想要 %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if tt.wantSrc && got.URL != src.URL {
				t.Fatalf("source = %q，想要 %q", got.URL, src.URL)
			}
		})
	}
}

// openTestPlayer 打开一个可解码的测试音源并返回 TrackEnded 需要的
// inner + 代号。
func openTestPlayer(t *testing.T, p *Player, src Source) (*mygoaudio.Player, uint64) {
	t.Helper()
	if err := p.Open(context.Background(), src); err != nil {
		t.Fatalf("Open(%q): %v", src.URL, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inner, p.innerGen
}

func TestTrackEndedAdvancesOnce(t *testing.T) {
	serverA, _ := newRangeServer(t, wavBytes(4000))
	serverB, _ := newRangeServer(t, wavBytes(4000))
	p := New()
	p.startPlayback = func() {}
	defer p.Close()

	srcA := Source{URL: serverA.URL + "/a"}
	srcB := Source{URL: serverB.URL + "/b"}
	inner, gen := openTestPlayer(t, p, srcA)

	var calls atomic.Int32
	p.SetNext(func(context.Context) (Source, bool, error) {
		calls.Add(1)
		return srcB, true, nil
	})
	if p.Source().URL != srcA.URL {
		t.Fatalf("Source() = %q，SetNext 不应立即切歌", p.Source().URL)
	}

	// 模拟 MyGo 的 OnEnd 回调。
	p.trackEnded(inner, gen)
	if calls.Load() != 1 {
		t.Fatalf("next 调用次数 = %d，想要 1", calls.Load())
	}
	if got := p.Source().URL; got != srcB.URL {
		t.Fatalf("续播后 Source() = %q，想要 %q", got, srcB.URL)
	}
	p.mu.Lock()
	attached := p.endInner == p.inner
	p.mu.Unlock()
	if !attached {
		t.Fatal("续播后的新 inner 没有挂上 OnEnd")
	}

	// 同一个旧 inner 再次触发（重复监听器/迟到回调）：不得再切一次。
	p.trackEnded(inner, gen)
	if calls.Load() != 1 {
		t.Fatalf("重复 OnEnd 触发了 %d 次 next", calls.Load())
	}
}

func TestTrackEndedIgnoresStaleTrack(t *testing.T) {
	serverA, _ := newRangeServer(t, wavBytes(4000))
	serverB, _ := newRangeServer(t, wavBytes(4000))
	p := New()
	p.startPlayback = func() {}
	defer p.Close()

	srcA := Source{URL: serverA.URL + "/a"}
	srcB := Source{URL: serverB.URL + "/b"}
	innerA, genA := openTestPlayer(t, p, srcA)
	if err := p.Open(context.Background(), srcB); err != nil {
		t.Fatalf("Open B: %v", err)
	}

	var calls atomic.Int32
	p.SetNext(func(context.Context) (Source, bool, error) {
		calls.Add(1)
		return srcA, true, nil
	})
	p.trackEnded(innerA, genA) // 旧 inner 的迟到回调
	if calls.Load() != 0 {
		t.Fatalf("过期回调触发了 %d 次 next", calls.Load())
	}
	if got := p.Source().URL; got != srcB.URL {
		t.Fatalf("Source() = %q，不应被过期回调改写", got)
	}
}

func TestTrackEndedWithoutNextDoesNothing(t *testing.T) {
	serverA, _ := newRangeServer(t, wavBytes(4000))
	p := New()
	p.startPlayback = func() {}
	defer p.Close()

	srcA := Source{URL: serverA.URL + "/a"}
	inner, gen := openTestPlayer(t, p, srcA)
	p.SetNext(nil)
	p.trackEnded(inner, gen)
	if got := p.Source().URL; got != srcA.URL {
		t.Fatalf("Source() = %q，未注入 next 不应切歌", got)
	}
}

func TestTrackEndedStopsOnEndOfQueueAndError(t *testing.T) {
	serverA, _ := newRangeServer(t, wavBytes(4000))
	p := New()
	p.startPlayback = func() {}
	defer p.Close()
	srcA := Source{URL: serverA.URL + "/a"}
	inner, gen := openTestPlayer(t, p, srcA)

	p.SetNext(func(context.Context) (Source, bool, error) { return Source{}, false, nil })
	p.trackEnded(inner, gen)
	if got := p.Source().URL; got != srcA.URL {
		t.Fatalf("队列到头后 Source() = %q", got)
	}

	p.SetNext(func(context.Context) (Source, bool, error) { return Source{}, false, errors.New("取源失败") })
	p.trackEnded(inner, gen) // 仍不应改变状态，也不应 panic/死锁
	if got := p.Source().URL; got != srcA.URL {
		t.Fatalf("取源失败后 Source() = %q", got)
	}
}

func TestSetNextBeforeOpenAttaches(t *testing.T) {
	serverA, _ := newRangeServer(t, wavBytes(4000))
	serverB, _ := newRangeServer(t, wavBytes(4000))
	p := New()
	p.startPlayback = func() {}
	defer p.Close()

	srcA := Source{URL: serverA.URL + "/a"}
	srcB := Source{URL: serverB.URL + "/b"}
	var calls atomic.Int32
	p.SetNext(func(context.Context) (Source, bool, error) {
		calls.Add(1)
		return srcB, true, nil
	})
	inner, gen := openTestPlayer(t, p, srcA)
	p.trackEnded(inner, gen)
	if calls.Load() != 1 || p.Source().URL != srcB.URL {
		t.Fatalf("先 SetNext 后 Open 未能续播：calls=%d source=%q", calls.Load(), p.Source().URL)
	}
}
