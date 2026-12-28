package cast

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDetectLoopRestart(t *testing.T) {
	cases := []struct {
		name    string
		prev    time.Duration
		pos     time.Duration
		dur     time.Duration
		stable  time.Duration
		playing bool
		want    bool
	}{
		// 上游 CastMediaTest.cpp:307-315 的固定向量。
		{"wrap-176-to-0", 176 * time.Second, 0, 180 * time.Second, 10 * time.Second, true, true},
		{"past-duration-180-to-191", 180 * time.Second, 191 * time.Second, 180 * time.Second, 30 * time.Second, true, true},
		{"stable-9999ms", 179 * time.Second, 0, 180 * time.Second, 9999 * time.Millisecond, true, false},
		{"prev-not-near-end", 130 * time.Second, 0, 180 * time.Second, 80 * time.Second, true, false},
		{"duration-zero", 179 * time.Second, 0, 0, 80 * time.Second, true, false},
		{"pos-negative", 179 * time.Second, -1, 180 * time.Second, 80 * time.Second, true, false},
		{"pos-not-near-start", 179 * time.Second, 50 * time.Second, 180 * time.Second, 80 * time.Second, true, false},
		{"short-track-16000-to-7000", 16 * time.Second, 7 * time.Second, 20 * time.Second, 20 * time.Second, true, false},
		{"short-track-20000-to-8000", 20 * time.Second, 8 * time.Second, 20 * time.Second, 20 * time.Second, true, false},
		// 100s 曲目：95s→1s 满足距终点 15s、回退≥10s、开头 15s。
		{"95-to-1", 95 * time.Second, 1 * time.Second, 100 * time.Second, 10 * time.Second, true, true},
		{"not-playing", 95 * time.Second, 1 * time.Second, 100 * time.Second, 20 * time.Second, false, false},
		{"normal-forward", 10 * time.Second, 11 * time.Second, 100 * time.Second, 20 * time.Second, true, false},
	}
	for _, c := range cases {
		if got := detectLoopRestart(c.prev, c.pos, c.dur, c.stable, c.playing); got != c.want {
			t.Errorf("%s: detectLoopRestart=%v want %v", c.name, got, c.want)
		}
	}
}

func newClockSession(t *testing.T, renderer *fakeRenderer, dur time.Duration) (*Session, *time.Time, *int, *sync.Mutex) {
	t.Helper()
	srv := httptest.NewServer(renderer)
	t.Cleanup(srv.Close)
	dev := newTestDevice(t, srv.URL)
	sess, err := NewSession(dev, NewRelay())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	now := time.Unix(1700000000, 0)
	sess.now = func() time.Time { return now }
	var ended int
	var mu sync.Mutex
	sess.SetOnEnded(func() { mu.Lock(); ended++; mu.Unlock() })
	ctx := context.Background()
	if err := sess.Load(ctx, Media{Title: "S", Duration: dur}, Source{URL: "http://cdn/a.mp3"}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := sess.Play(ctx); err != nil {
		t.Fatalf("Play: %v", err)
	}
	return sess, &now, &ended, &mu
}

// 设备单曲循环回卷（不报 STOPPED）95s→1s 应触发一次 onEnded，供上层续播。
func TestSessionLoopRestart95To1FiresEnded(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	sess, now, ended, mu := newClockSession(t, renderer, 100*time.Second)
	defer sess.Close()
	*now = now.Add(3 * time.Second) // 越过命令宽限
	renderer.mu.Lock()
	renderer.playing = true
	renderer.position = 95 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce()                  // 建立 lastPos=95
	*now = now.Add(12 * time.Second) // 距 Load 已稳定 15s
	renderer.mu.Lock()
	renderer.playing = true
	renderer.position = 1 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce()
	mu.Lock()
	got := *ended
	mu.Unlock()
	if got != 1 {
		t.Fatalf("95s→1s 应触发 onEnded 一次，实际 %d", got)
	}
}

// 用户从 95s Seek 到 0s 不能被误判成循环回卷：命令 pending 宽限 + Seek 后
// loopGuard 重置（稳定不足 10s）都必须阻止 onEnded。
func TestSessionSeek95To0DoesNotFireEnded(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	sess, now, ended, mu := newClockSession(t, renderer, 100*time.Second)
	defer sess.Close()
	*now = now.Add(3 * time.Second)
	renderer.mu.Lock()
	renderer.playing = true
	renderer.position = 95 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce() // 建立 lastPos=95
	*now = now.Add(12 * time.Second)

	if err := sess.Seek(context.Background(), 0); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	// 模拟设备尚未应用 Seek：下一次轮询仍报旧位置 95s。
	renderer.mu.Lock()
	renderer.playing = true
	renderer.position = 95 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce()                 // pending，跳过回卷
	*now = now.Add(3 * time.Second) // pending 结束但稳定仅 3s < 10s
	renderer.mu.Lock()
	renderer.position = 0
	renderer.mu.Unlock()
	sess.pollOnce()
	mu.Lock()
	got := *ended
	mu.Unlock()
	if got != 0 {
		t.Fatalf("Seek 95s→0s 不应触发 onEnded，实际 %d", got)
	}
}

// relay 上游 401 → 触发 onExpired 回调，并把 502 回给渲染器。
func TestRelayUpstreamExpiredNotifies(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer upstream.Close()

	r := newTestRelay(map[string]*relayEntry{"tok": {source: Source{URL: upstream.URL}}})
	got := make(chan string, 1)
	r.SetOnExpired(func(token string) { got <- token })
	rec := httptest.NewRecorder()
	r.handle(rec, httptest.NewRequest(http.MethodGet, "/tok", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("过期源应回 502，实际 %d", rec.Code)
	}
	select {
	case tok := <-got:
		if tok != "tok" {
			t.Fatalf("onExpired token=%q want tok", tok)
		}
	case <-time.After(time.Second):
		t.Fatal("401 未触发 onExpired")
	}
}

// 非 401/403/410 的正常上游不应触发过期回调。
func TestRelayNormalStatusNoExpiry(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer upstream.Close()
	r := newTestRelay(map[string]*relayEntry{"tok": {source: Source{URL: upstream.URL}}})
	fired := make(chan struct{}, 1)
	r.SetOnExpired(func(string) { fired <- struct{}{} })
	rec := httptest.NewRecorder()
	r.handle(rec, httptest.NewRequest(http.MethodGet, "/tok", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("正常源应 200，实际 %d", rec.Code)
	}
	select {
	case <-fired:
		t.Fatal("正常 200 不应触发过期回调")
	case <-time.After(100 * time.Millisecond):
	}
}

// 连接时 best-effort GetProtocolInfo：有 ConnectionManager 时记下令牌 Sink。
func TestSessionFetchProtocolInfo(t *testing.T) {
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>`+
			`<deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType>`+
			`<friendlyName>CM音箱</friendlyName><UDN>uuid:cm</UDN><serviceList>`+
			`<service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><serviceId>av</serviceId><controlURL>`+srv.URL+`/av</controlURL></service>`+
			`<service><serviceType>urn:schemas-upnp-org:service:ConnectionManager:1</serviceType><serviceId>cm</serviceId><controlURL>`+srv.URL+`/cm</controlURL></service>`+
			`</serviceList></device></root>`)
	})
	av := &fakeRenderer{duration: 60 * time.Second}
	mux.Handle("/av", av)
	mux.HandleFunc("/cm", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>`+
			`<u:GetProtocolInfoResponse xmlns:u="urn:schemas-upnp-org:service:ConnectionManager:1">`+
			`<Source></Source><Sink>http-get:*:audio/mpeg:*,http-get:*:audio/flac:*</Sink>`+
			`</u:GetProtocolInfoResponse></s:Body></s:Envelope>`)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	dev, err := LoadDevice(context.Background(), srv.URL+"/desc.xml")
	if err != nil {
		t.Fatalf("LoadDevice: %v", err)
	}
	sess, err := NewSession(dev, NewRelay())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	sess.FetchProtocolInfo(context.Background())
	if got := sess.ProtocolInfo(); !strings.Contains(got, "audio/mpeg") {
		t.Fatalf("ProtocolInfo=%q 应含 audio/mpeg", got)
	}
}

// 同一个 token 的多个 401/403/410 只通知一次，避免渲染器多 Range 请求触发重载风暴。
func TestRelayExpiredOneShotPerToken(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer upstream.Close()

	r := newTestRelay(map[string]*relayEntry{"tok": {source: Source{URL: upstream.URL}}})
	var mu sync.Mutex
	calls := 0
	r.SetOnExpired(func(token string) { mu.Lock(); calls++; mu.Unlock() })
	for i := 0; i < 5; i++ {
		rec := httptest.NewRecorder()
		r.handle(rec, httptest.NewRequest(http.MethodGet, "/tok", nil))
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	got := calls
	mu.Unlock()
	if got != 1 {
		t.Fatalf("同一 token 过期应只通知一次，实际 %d", got)
	}
}
