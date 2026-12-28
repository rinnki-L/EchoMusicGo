package cast

// 媒体中转（Relay）：把当前音源以带随机凭据的本地 HTTP 地址暴露给投放设备，
// 由设备自行拉流（DLNA 的 AVTransport 需要一个可被设备访问的 URI）。设备会用
// Range 请求跳读，所以中转把每个请求连同 Range 头转发给上游 CDN，并把状态码与
// Content-Type/Length/Range/Accept-Ranges 原样回传，从而支持拖动进度。
//
// 上游若需要额外请求头（UA 等）由 Source.Headers 提供；签名 query 在 URL 里，
// 全程不进日志。token 是 128 位随机数，等同于一次行权凭据：旧 token 在会话
// 切换时 release，随机猜测不可行。

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// proxyHeaders are the response headers copied from the upstream audio source.
var proxyHeaders = []string{
	"Content-Type",
	"Content-Length",
	"Content-Range",
	"Accept-Ranges",
	"Content-Encoding",
	"Cache-Control",
	"Last-Modified",
	"ETag",
}

type relayEntry struct {
	source Source
}

// Relay is a tiny authenticated reverse proxy bound to the LAN address.
type Relay struct {
	mu        sync.RWMutex
	srv       *http.Server
	ln        net.Listener
	baseURL   string
	entries   map[string]*relayEntry
	expired   map[string]bool // 每个 token 的 401/403/410 只通知一次
	client    *http.Client
	onExpired func(token string)
}

// NewRelay returns an unstarted relay.
func NewRelay() *Relay {
	return &Relay{
		entries: make(map[string]*relayEntry),
		expired: make(map[string]bool),
		client: &http.Client{Transport: &http.Transport{
			Proxy:               nil,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     30 * time.Second,
		}},
	}
}

// Start binds a listener reachable from targetHost and begins serving. The base
// URL is http://<lan-ip>:<port>.
func (r *Relay) Start(targetHost string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.srv != nil {
		return nil
	}
	ip, err := lanIPFor(targetHost)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", "0"))
	if err != nil {
		return err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	r.ln = ln
	r.baseURL = "http://" + net.JoinHostPort(ip.String(), fmt.Sprintf("%d", port))
	mux := http.NewServeMux()
	mux.HandleFunc("/", r.handle)
	r.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func(srv *http.Server) { _ = srv.Serve(ln) }(r.srv)
	return nil
}

// BaseURL returns the relay root (empty before Start).
func (r *Relay) BaseURL() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.baseURL
}

// Register maps src to a fresh token path and returns the full URL plus a
// release func that invalidates it.
func (r *Relay) Register(src Source) (string, func()) {
	token := randomToken()
	r.mu.Lock()
	r.entries[token] = &relayEntry{source: src}
	delete(r.expired, token) // 新 token 重置 one-shot（token 唯一，防御性）
	base := r.baseURL
	r.mu.Unlock()
	release := func() {
		r.mu.Lock()
		delete(r.entries, token)
		delete(r.expired, token)
		r.mu.Unlock()
	}
	return strings.TrimRight(base, "/") + "/" + token, release
}

// SetOnExpired registers a callback invoked (asynchronously) when the upstream
// for a registered token answers 401/403/410 — i.e. the signed URL expired. The
// session uses it to trigger a fresh Resolve + Load. token is the relay path
// segment; it is never logged.
func (r *Relay) SetOnExpired(fn func(token string)) {
	r.mu.Lock()
	r.onExpired = fn
	r.mu.Unlock()
}

// notifyExpired fires the callback once per token when the upstream signed URL
// is no longer valid (401/403/410). Renderers issue multiple Range requests, so
// a single expired URL must not cause a reload storm.
func (r *Relay) notifyExpired(token string) {
	r.mu.Lock()
	fn := r.onExpired
	// 没有订阅者时不消费 one-shot：Session 可能在 SetAVTransportURI 之后才
	// 注册回调，窗口内的首次 401/403/410 必须留给注册后的下一次请求。
	if fn == nil {
		r.mu.Unlock()
		return
	}
	if r.expired[token] {
		r.mu.Unlock()
		return
	}
	r.expired[token] = true
	r.mu.Unlock()
	go fn(token)
}

// Close stops serving and drops all entries.
func (r *Relay) Close() {
	r.mu.Lock()
	srv, ln := r.srv, r.ln
	r.srv, r.ln, r.baseURL = nil, nil, ""
	r.entries = make(map[string]*relayEntry)
	r.expired = make(map[string]bool)
	r.onExpired = nil
	r.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
	if ln != nil {
		_ = ln.Close()
	}
	// 关闭到上游 CDN 的空闲连接，避免会话切换后残留 keep-alive 连接。
	if r.client != nil {
		r.client.CloseIdleConnections()
	}
}

func (r *Relay) entry(token string) (*relayEntry, bool) {
	r.mu.RLock()
	e, ok := r.entries[token]
	r.mu.RUnlock()
	return e, ok
}

func (r *Relay) handle(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(req.URL.Path, "/")
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, req)
		return
	}
	e, ok := r.entry(token)
	if !ok {
		http.NotFound(w, req)
		return
	}
	r.proxy(w, req, token, e.source)
}

func (r *Relay) proxy(w http.ResponseWriter, req *http.Request, token string, src Source) {
	up, err := http.NewRequestWithContext(req.Context(), http.MethodGet, src.URL, nil)
	if err != nil {
		http.Error(w, "bad source", http.StatusBadGateway)
		return
	}
	for k, v := range src.Headers {
		up.Header.Set(k, v)
	}
	if rng := req.Header.Get("Range"); rng != "" {
		up.Header.Set("Range", rng)
	}
	resp, err := r.client.Do(up)
	if err != nil {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	// 401/403/410：签名 URL 已失效/被拒。触发上层重新取址+装载（异步），并把
	// 错误回给渲染器让它重试；不把失效 URL 或凭证写进日志。
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone {
		r.notifyExpired(token)
		http.Error(w, "upstream source expired", http.StatusBadGateway)
		return
	}
	for _, h := range proxyHeaders {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if req.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, resp.Body)
}

// lanIPFor returns the local IPv4 address the kernel would use to reach host.
func lanIPFor(host string) (net.IP, error) {
	if strings.TrimSpace(host) == "" {
		host = "8.8.8.8"
	}
	conn, err := net.Dial("udp4", net.JoinHostPort(host, "1900"))
	if err != nil {
		return nil, ErrNoLANAddress
	}
	defer conn.Close()
	la, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || la.IP == nil || la.IP.IsUnspecified() {
		return nil, ErrNoLANAddress
	}
	return la.IP, nil
}

func randomToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failing is catastrophic; use a time-derived fallback that is
		// still unguessable enough for a LAN session and never logged.
		return hex.EncodeToString([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
	}
	return hex.EncodeToString(b)
}
