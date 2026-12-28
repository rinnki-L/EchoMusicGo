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

// N1：旧 token 的迟到过期回调不能污染新 token 的 sourceExpired。
func TestSessionOldTokenExpiryDoesNotPolluteNewToken(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	srv := httptest.NewServer(renderer)
	defer srv.Close()
	dev := newTestDevice(t, srv.URL)
	relay := NewRelay()
	sess, err := NewSession(dev, relay)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()
	ctx := context.Background()
	if err := sess.Load(ctx, Media{Title: "old", Duration: 100 * time.Second}, Source{URL: "http://cdn/old"}); err != nil {
		t.Fatalf("Load old: %v", err)
	}
	sess.mu.Lock()
	oldToken := sess.token
	sess.mu.Unlock()
	relay.mu.RLock()
	oldCallback := relay.onExpired
	relay.mu.RUnlock()
	if oldCallback == nil {
		t.Fatal("old Load 应已注册过期回调")
	}
	if err := sess.Load(ctx, Media{Title: "new", Duration: 100 * time.Second}, Source{URL: "http://cdn/new"}); err != nil {
		t.Fatalf("Load new: %v", err)
	}
	sess.mu.Lock()
	newToken := sess.token
	sess.mu.Unlock()
	// 直接调用旧 token 的旧回调（模拟旧 HTTP 请求在新 Load 之后才收到 401）。
	oldCallback(oldToken)
	sess.mu.Lock()
	expired := sess.sourceExpired
	sess.mu.Unlock()
	if expired {
		t.Fatal("旧 token 迟到回调不应把新 token 标为已过期")
	}
	var calls int
	var mu sync.Mutex
	sess.SetOnSourceExpired(func() { mu.Lock(); calls++; mu.Unlock() })
	relay.notifyExpired(newToken)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := calls
		mu.Unlock()
		if got == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("新 token 真实过期未触发 onExpired")
}

// N2：没有订阅者时过期通知不能消费 one-shot。
func TestRelayExpiredNotConsumedWithoutCallback(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer upstream.Close()
	r := newTestRelay(map[string]*relayEntry{"tok": {source: Source{URL: upstream.URL}}})
	r.notifyExpired("tok") // 无回调：不应记录 expired
	got := make(chan string, 1)
	r.SetOnExpired(func(token string) { got <- token })
	r.notifyExpired("tok")
	select {
	case tok := <-got:
		if tok != "tok" {
			t.Fatalf("token=%q", tok)
		}
	case <-time.After(time.Second):
		t.Fatal("无回调时消费了 one-shot，注册后真实过期被吞")
	}
}

// N2：设备在 SetAVTransportURI 内部就拉流收到 401，此时回调必须已注册并触发。
func TestSessionExpiryDuringSetAVTransportURIFires(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	relay := NewRelay()
	renderer.onSetURI = func(uri string) {
		relay.notifyExpired(lastPathSegment(uri))
	}
	srv := httptest.NewServer(renderer)
	defer srv.Close()
	dev := newTestDevice(t, srv.URL)
	sess, err := NewSession(dev, relay)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()
	var calls int
	var mu sync.Mutex
	sess.SetOnSourceExpired(func() { mu.Lock(); calls++; mu.Unlock() })
	if err := sess.Load(context.Background(), Media{Title: "S", Duration: 100 * time.Second}, Source{URL: "http://cdn/a.mp3"}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := calls
		mu.Unlock()
		if got == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("SetAVTransportURI 窗口内的首次 401 未触发 onExpired")
}

// N4：Load 窗口内（新 token 已写入、uri/duration/position 仍是旧曲）pollOnce
// 必须直接跳过，不能把旧 TrackURI 误判为接管或触发旧曲 ended。
func TestSessionPollSkippedDuringLoadWindow(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	srv := httptest.NewServer(renderer)
	defer srv.Close()
	dev := newTestDevice(t, srv.URL)
	sess, err := NewSession(dev, NewRelay())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()
	var ended int
	var mu sync.Mutex
	sess.SetOnEnded(func() { mu.Lock(); ended++; mu.Unlock() })
	ctx := context.Background()
	if err := sess.Load(ctx, Media{Title: "old", Duration: 100 * time.Second}, Source{URL: "http://cdn/old"}); err != nil {
		t.Fatalf("Load old: %v", err)
	}
	if err := sess.Play(ctx); err != nil {
		t.Fatalf("Play: %v", err)
	}
	renderer.mu.Lock()
	renderer.playing = true
	renderer.position = 99 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce() // 旧曲建立 seenPlay/near-end

	// 模拟 Load 已写新 token、尚未换 uri/status 的窗口。
	sess.mu.Lock()
	sess.loading = true
	sess.token = "new-token"
	sess.mu.Unlock()
	sess.pollOnce()
	sess.mu.Lock()
	token := sess.token
	loaded := sess.status.Loaded
	loading := sess.loading
	sess.mu.Unlock()
	mu.Lock()
	gotEnded := ended
	mu.Unlock()
	if token != "new-token" || !loaded || !loading {
		t.Fatalf("Load 窗口状态被 pollOnce 改写: token=%q loaded=%v loading=%v", token, loaded, loading)
	}
	if gotEnded != 0 {
		t.Fatalf("Load 窗口不应触发旧曲 onEnded，实际 %d", gotEnded)
	}
}

// N4：真实 Load 动作期间 loading 必须已置位，且 SetAVTransportURI 内新 token
// 首次 401 仍能触发 onExpired（旧播放会话不干扰）。
func TestSessionLoadWindowEarlyExpiryWithOldSession(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	relay := NewRelay()
	srv := httptest.NewServer(renderer)
	defer srv.Close()
	dev := newTestDevice(t, srv.URL)
	sess, err := NewSession(dev, relay)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()
	ctx := context.Background()
	if err := sess.Load(ctx, Media{Title: "old", Duration: 100 * time.Second}, Source{URL: "http://cdn/old"}); err != nil {
		t.Fatalf("Load old: %v", err)
	}
	if err := sess.Play(ctx); err != nil {
		t.Fatalf("Play old: %v", err)
	}
	var loadingSeen bool
	renderer.onSetURI = func(uri string) {
		sess.mu.Lock()
		loadingSeen = sess.loading
		sess.mu.Unlock()
		relay.notifyExpired(lastPathSegment(uri))
	}
	var calls int
	var mu sync.Mutex
	sess.SetOnSourceExpired(func() { mu.Lock(); calls++; mu.Unlock() })
	if err := sess.Load(ctx, Media{Title: "new", Duration: 200 * time.Second}, Source{URL: "http://cdn/new"}); err != nil {
		t.Fatalf("Load new: %v", err)
	}
	if !loadingSeen {
		t.Fatal("SetAVTransportURI 期间 loading 未置位")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := calls
		mu.Unlock()
		if got == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("Load 窗口内新 token 的首次 401 未触发 onExpired")
}
