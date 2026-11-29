package player

import (
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// wavBytes 生成一个短 WAV：8kHz 单声道 16-bit PCM，n 帧静音/低频。
func wavBytes(frames int) []byte {
	const rate = 8000
	dataLen := frames * 2 // 16-bit mono
	buf := make([]byte, 44+dataLen)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataLen))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // mono
	binary.LittleEndian.PutUint32(buf[24:28], rate)
	binary.LittleEndian.PutUint32(buf[28:32], rate*2)
	binary.LittleEndian.PutUint16(buf[32:34], 2) // block align
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataLen))
	for i := 0; i < frames; i++ {
		// 0.1 幅度方波，便于解码器读到非零样本。
		sample := int16(0)
		if i%100 < 50 {
			sample = 3000
		}
		binary.LittleEndian.PutUint16(buf[44+i*2:], uint16(sample))
	}
	return buf
}

// 自定义 header 必须带到服务端。
func TestOpenPassesHeaders(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		w.Write(wavBytes(8000)) // 1 秒
	}))
	defer srv.Close()

	p := New()
	err := p.Open(context.Background(), Source{
		URL:     srv.URL + "/audio?signature=redacted",
		Headers: map[string]string{"Authorization": "fixture-token", "X-Kugou": "v1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if got == nil {
		t.Fatal("server did not receive request")
	}
	if got.Header.Get("Authorization") != "fixture-token" || got.Header.Get("X-Kugou") != "v1" {
		t.Fatalf("headers = %v", got.Header)
	}
	if d := p.Duration(); d != time.Second {
		t.Fatalf("duration = %v, want 1s", d)
	}
	if p.Source().URL == "" {
		t.Fatal("source not recorded")
	}
}

// 播放/暂停/停止/音量/seek/position/duration 行为。
func TestPlayerControls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(wavBytes(16000)) // 2 秒
	}))
	defer srv.Close()
	p := New()
	if err := p.Open(context.Background(), Source{URL: srv.URL}); err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	if p.Duration() != 2*time.Second {
		t.Fatalf("duration = %v", p.Duration())
	}
	if p.Playing() {
		t.Fatal("player must start paused")
	}
	p.Play()
	if !p.Playing() {
		t.Fatal("Playing() false after Play()")
	}
	p.Pause()
	if p.Playing() {
		t.Fatal("Playing() true after Pause()")
	}
	p.SetVolume(0.25)
	if p.Volume() != 0.25 {
		t.Fatalf("Volume = %v", p.Volume())
	}
	p.Seek(500 * time.Millisecond)
	if pos := p.Position(); pos < 500*time.Millisecond || pos > 510*time.Millisecond {
		t.Fatalf("Position after seek = %v", pos)
	}
	p.Stop()
	if p.Playing() || p.Position() != 0 {
		t.Fatalf("after Stop: playing=%v pos=%v", p.Playing(), p.Position())
	}
}

// 未打开音源时控制类方法不 panic，查询类返回零值。
func TestPlayerWithoutSource(t *testing.T) {
	p := New()
	p.Play()
	p.Pause()
	p.Stop()
	p.Seek(time.Second)
	p.SetVolume(0.5)
	if p.Playing() || p.Position() != 0 || p.Duration() != 0 || p.Volume() != 0.5 {
		t.Fatalf("unexpected state: playing=%v pos=%v dur=%v vol=%v",
			p.Playing(), p.Position(), p.Duration(), p.Volume())
	}
	off := p.OnEnd(func() {})
	off()
	p.Close()
}

// OnEnd：注册与注销不 panic；回调注册后可注销。
func TestPlayerOnEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(wavBytes(800))
	}))
	defer srv.Close()
	p := New()
	if err := p.Open(context.Background(), Source{URL: srv.URL}); err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	called := make(chan struct{}, 1)
	off := p.OnEnd(func() { called <- struct{}{} })
	off()
	select {
	case <-called:
		t.Fatal("off() did not remove listener")
	case <-time.After(30 * time.Millisecond):
	}
}

// OnEnd：短音源真实播放时回调触发（不依赖 MyGo 内部测试钩子）。
func TestPlayerOnEndFires(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(wavBytes(400)) // 50ms
	}))
	defer srv.Close()
	p := New()
	if err := p.Open(context.Background(), Source{URL: srv.URL}); err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	done := make(chan struct{}, 1)
	p.OnEnd(func() { done <- struct{}{} })
	p.Play()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("OnEnd did not fire after playback")
	}
}

// 主 URL 失败（HTTP 500）时自动回退到备 URL。
func TestOpenFallback(t *testing.T) {
	var backupHits int
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backupHits++
		w.Write(wavBytes(8000))
	}))
	defer backup.Close()
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer primary.Close()

	p := New()
	err := p.Open(context.Background(), Source{
		URL:     primary.URL,
		Headers: map[string]string{"Authorization": "fixture-token"},
		Backup:  []string{backup.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if backupHits != 1 {
		t.Fatalf("backup hits = %d, want 1", backupHits)
	}
	if p.Duration() != time.Second {
		t.Fatalf("duration = %v", p.Duration())
	}
}

// 解码失败（非 WAV）也触发回退。
func TestOpenFallbackOnDecodeFailure(t *testing.T) {
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(wavBytes(8000))
	}))
	defer backup.Close()
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not audio"))
	}))
	defer primary.Close()

	p := New()
	if err := p.Open(context.Background(), Source{URL: primary.URL, Backup: []string{backup.URL}}); err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.Duration() != time.Second {
		t.Fatalf("duration = %v", p.Duration())
	}
}

// 取消 ctx 能中断下载：服务器不回包，Open 应快速返回。
func TestOpenCancelDownload(t *testing.T) {
	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		time.Sleep(2 * time.Second)
		w.Write(wavBytes(8000))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	p := New()
	begin := time.Now()
	err := p.Open(ctx, Source{URL: srv.URL})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if time.Since(begin) > time.Second {
		t.Fatalf("cancel took too long: %v", time.Since(begin))
	}
	<-started
}

// 切歌时关闭旧音源，Source 更新为新音源。
func TestOpenReplacesSource(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(wavBytes(8000))
	}))
	defer srv.Close()
	p := New()
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/one"}); err != nil {
		t.Fatal(err)
	}
	first := p.inner
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/two"}); err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.inner == first {
		t.Fatal("player not replaced")
	}
	if !strings.HasSuffix(p.Source().URL, "/two") {
		t.Fatalf("source = %q", p.Source().URL)
	}
}

// 错误不泄露 URL/签名/token。
func TestErrorsDoNotLeakSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	p := New()
	err := p.Open(context.Background(), Source{
		URL:     srv.URL + "/secret-path?token=SECRET_VALUE",
		Headers: map[string]string{"Authorization": "SECRET_TOKEN"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	for _, secret := range []string{"SECRET_VALUE", "SECRET_TOKEN", "secret-path", srv.URL} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked %q: %v", secret, err)
		}
	}
}

// 解码失败的错误文本不含底层音频错误细节（可能含数据）。
func TestDecodeErrorIsSafe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("private-audio-bytes"))
	}))
	defer srv.Close()
	p := New()
	err := p.Open(context.Background(), Source{URL: srv.URL})
	if err == nil || strings.Contains(err.Error(), "private-audio-bytes") {
		t.Fatalf("unexpected error: %v", err)
	}
}
