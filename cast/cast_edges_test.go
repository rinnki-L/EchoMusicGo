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
	dur := 100 * time.Second
	cases := []struct {
		name    string
		prev    time.Duration
		pos     time.Duration
		playing bool
		want    bool
	}{
		{"wrap-near-end", 99 * time.Second, 1 * time.Second, true, true},
		{"wrap-exact-end", 100 * time.Second, 500 * time.Millisecond, true, true},
		{"normal-forward", 10 * time.Second, 11 * time.Second, true, false},
		{"prev-not-near-end", 50 * time.Second, 1 * time.Second, true, false},
		{"pos-not-near-start", 99 * time.Second, 10 * time.Second, true, false},
		{"not-playing", 99 * time.Second, 1 * time.Second, false, false},
	}
	for _, c := range cases {
		if got := detectLoopRestart(c.prev, c.pos, dur, c.playing); got != c.want {
			t.Errorf("%s: detectLoopRestart=%v want %v", c.name, got, c.want)
		}
	}
	// 无时长（0）时永不判定回卷。
	if detectLoopRestart(99*time.Second, 1*time.Second, 0, true) {
		t.Error("duration=0 不应判回卷")
	}
}

// 设备单曲循环回卷（不报 STOPPED）也应触发一次 onEnded，供上层续播。
func TestSessionLoopRestartFiresEnded(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	srv := httptest.NewServer(renderer)
	defer srv.Close()
	dev := newTestDevice(t, srv.URL)
	sess, err := NewSession(dev, NewRelay())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	var ended int
	var mu sync.Mutex
	sess.SetOnEnded(func() { mu.Lock(); ended++; mu.Unlock() })
	ctx := context.Background()
	if err := sess.Load(ctx, Media{Title: "S", Duration: 100 * time.Second}, Source{URL: "http://cdn/a.mp3"}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := sess.Play(ctx); err != nil {
		t.Fatalf("Play: %v", err)
	}
	// 一次 playing 轮询：位置贴终点。
	renderer.mu.Lock()
	renderer.playing = true
	renderer.position = 99 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce()
	// 设备循环回卷到开头（仍在播放）。
	renderer.mu.Lock()
	renderer.playing = true
	renderer.position = 1 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce()
	mu.Lock()
	got := ended
	mu.Unlock()
	if got != 1 {
		t.Fatalf("loop-restart 应触发 onEnded 一次，实际 %d", got)
	}
	// 再轮询不应重复触发（endedFired 已置位）。
	sess.pollOnce()
	mu.Lock()
	if ended != 1 {
		t.Fatalf("重复轮询不应再触发，实际 %d", ended)
	}
	mu.Unlock()
	sess.Close()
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
