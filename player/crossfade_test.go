package player

import (
	"context"
	"math"
	"testing"
	"time"

	"probe/domain"
)

// 双轨混音边界：t=0 旧轨满、新轨零；t=1 旧轨零、新轨满；中点等功率
// 两条曲线平方和为 1。这里直接验证 rampCrossfade 使用的两条增益曲线。
func TestCrossfadeMixBoundaries(t *testing.T) {
	for _, curve := range []FadeCurve{FadeEqualPower, FadeLinear} {
		if out, in := fadeOutGain(curve, 0), fadeGain(curve, 0); out != 1 || in != 0 {
			t.Errorf("curve=%d 起点 out=%v in=%v want 1/0", curve, out, in)
		}
		if out, in := fadeOutGain(curve, 1), fadeGain(curve, 1); out != 0 || in != 1 {
			t.Errorf("curve=%d 终点 out=%v in=%v want 0/1", curve, out, in)
		}
		out, in := fadeOutGain(curve, 0.5), fadeGain(curve, 0.5)
		if curve == FadeEqualPower {
			if math.Abs(out*out+in*in-1) > 1e-9 {
				t.Errorf("等功率中点能量=%v want 1", out*out+in*in)
			}
		} else if math.Abs(out+in-1) > 1e-9 {
			t.Errorf("线性中点幅度和=%v want 1", out+in)
		}
	}
}

func TestPreloadPreparesCrossfadeTrack(t *testing.T) {
	nextSrv, _ := newRangeServer(t, wavBytes(2000))
	p := New()
	p.startPlayback = func() {}
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 100 * time.Millisecond, Curve: FadeEqualPower})
	defer p.Close()

	src := Source{URL: nextSrv.URL + "/next"}
	if err := p.Preload(context.Background(), src); err != nil {
		t.Fatalf("Preload: %v", err)
	}
	p.mu.Lock()
	pending := p.crossfadePending
	p.mu.Unlock()
	if pending == nil {
		t.Fatal("淡变开启时 Preload 应预解码下一首")
	}
	if pending.src.URL != src.URL {
		t.Fatalf("pending source=%q", pending.src.URL)
	}
	// 关闭淡变应丢弃 pending，避免占着解码器/网络连接。
	p.SetCrossfade(CrossfadeSettings{Enabled: false, Duration: 100 * time.Millisecond})
	p.mu.Lock()
	pending = p.crossfadePending
	p.mu.Unlock()
	if pending != nil {
		t.Fatal("关闭淡变后 pending 应被清理")
	}
}

func TestStartCrossfadeAdoptsPreparedTrack(t *testing.T) {
	oldSrv, _ := newRangeServer(t, wavBytes(8000))
	newSrv, _ := newRangeServer(t, wavBytes(4000))
	p := New()
	p.startPlayback = func() {}
	defer p.Close()

	if err := p.Open(context.Background(), Source{URL: oldSrv.URL + "/old"}); err != nil {
		t.Fatalf("Open old: %v", err)
	}
	p.SetVolume(0.6)
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 120 * time.Millisecond, Curve: FadeEqualPower})
	p.Play()

	next := Source{URL: newSrv.URL + "/new"}
	if err := p.Preload(context.Background(), next); err != nil {
		t.Fatalf("Preload next: %v", err)
	}
	if err := p.StartCrossfade(context.Background(), next); err != nil {
		t.Fatalf("StartCrossfade: %v", err)
	}
	// 立即：新源已是当前源，旧轨在后台淡出。
	if got := p.Source().URL; got != next.URL {
		t.Fatalf("交叠后 Source=%q want %q", got, next.URL)
	}
	if !p.Playing() {
		t.Fatal("交叠后应继续播放")
	}
	time.Sleep(220 * time.Millisecond)
	p.mu.Lock()
	xf := p.crossfadeOut
	pending := p.crossfadePending
	inner := p.inner
	p.mu.Unlock()
	if xf != nil {
		t.Fatal("淡变结束后旧轨应已关闭")
	}
	if pending != nil {
		t.Fatal("交叠消费后 pending 应清空")
	}
	if inner == nil {
		t.Fatal("缺少当前音源")
	}
	if v := inner.Volume(); math.Abs(v-0.6) > 1e-6 {
		t.Fatalf("新轨结束音量=%v want 0.6", v)
	}
}

func TestStartCrossfadeWithoutPendingStillOverlaps(t *testing.T) {
	oldSrv, _ := newRangeServer(t, wavBytes(8000))
	newSrv, _ := newRangeServer(t, wavBytes(4000))
	p := New()
	p.startPlayback = func() {}
	defer p.Close()

	if err := p.Open(context.Background(), Source{URL: oldSrv.URL + "/old"}); err != nil {
		t.Fatal(err)
	}
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 80 * time.Millisecond, Curve: FadeLinear})
	p.Play()
	next := Source{URL: newSrv.URL + "/new"}
	if err := p.StartCrossfade(context.Background(), next); err != nil {
		t.Fatalf("无 pending 也应能现开交叠: %v", err)
	}
	if got := p.Source().URL; got != next.URL {
		t.Fatalf("Source=%q want %q", got, next.URL)
	}
	time.Sleep(180 * time.Millisecond)
	p.mu.Lock()
	xf := p.crossfadeOut
	p.mu.Unlock()
	if xf != nil {
		t.Fatal("淡变未结束")
	}
}

// Play 在已有双轨淡变时必须先收束淡变：用户按播放/继续时不能把仍在
// 淡出的旧轨留在后台继续发声。
func TestPlayFinishesCrossfade(t *testing.T) {
	oldSrv, _ := newRangeServer(t, wavBytes(8000))
	newSrv, _ := newRangeServer(t, wavBytes(4000))
	p := New()
	p.startPlayback = func() {}
	defer p.Close()
	if err := p.Open(context.Background(), Source{URL: oldSrv.URL + "/old"}); err != nil {
		t.Fatal(err)
	}
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 500 * time.Millisecond, Curve: FadeLinear})
	p.Play()
	if err := p.StartCrossfade(context.Background(), Source{URL: newSrv.URL + "/new"}); err != nil {
		t.Fatalf("StartCrossfade: %v", err)
	}
	if !p.Crossfading() {
		t.Fatal("刚开始交叠时应处于 crossfade 中")
	}
	p.Play()
	if p.Crossfading() {
		t.Fatal("Play 前应收束在途双轨淡变")
	}
}

func TestStartCrossfadeRejectsWithoutPlayback(t *testing.T) {
	p := New()
	p.SetCrossfade(CrossfadeSettings{Enabled: true, Duration: 100 * time.Millisecond})
	if err := p.StartCrossfade(context.Background(), Source{URL: "http://example.invalid/x"}); err == nil {
		t.Fatal("没有播放中的音源应拒绝交叠")
	}
}

func TestQueuePeekNextModes(t *testing.T) {
	q := NewQueue(
		crossfadeSong("1"), crossfadeSong("2"), crossfadeSong("3"),
	)
	q.SetIndex(1)
	if song, ok := q.PeekNext(); !ok || song.ID != "3" {
		t.Fatalf("顺序 PeekNext=%+v ok=%v", song, ok)
	}
	if q.Index() != 1 {
		t.Fatal("PeekNext 不应移动索引")
	}
	q.SetMode(PlayModeLoop)
	q.SetIndex(2)
	if song, ok := q.PeekNext(); !ok || song.ID != "1" {
		t.Fatalf("列表循环 PeekNext=%+v ok=%v", song, ok)
	}
	q.SetMode(PlayModeSingle)
	q.SetIndex(1)
	if song, ok := q.PeekNext(); !ok || song.ID != "2" {
		t.Fatalf("单曲循环 PeekNext=%+v ok=%v", song, ok)
	}
	q.SetMode(PlayModeShuffle)
	if _, ok := q.PeekNext(); ok {
		t.Fatal("随机模式不应预测")
	}
}

func crossfadeSong(id string) domain.SearchSong {
	return domain.SearchSong{SongSummary: domain.SongSummary{ID: id, Title: "歌" + id}}
}
