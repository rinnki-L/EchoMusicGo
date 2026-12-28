package services

// 登录 SSA 挑战的本机回环浏览器会话（对齐上游 services/account/
// BrowserVerificationSession.cpp 与 services/account/web/browser-verification.html）。
//
// 上游用 Chromium 应用窗口加载本机回环页面；我们没有内嵌 WebView，也无需
// 伪造一个：页面由本机 127.0.0.1 临时端口提供，用系统默认浏览器打开即可。
// nonce 只存在于 URL fragment，页面加载后立即 history.replaceState 丢掉；HTTP
// 请求只接受同源 + 自定义 header，避免任意网页代替用户提交回执。
//
// 诚实边界：本文件只搬运官方网页验证码的回执，不生成/不伪造验证成功。
// 回执是否被服务端接受由 /v4/verify_user_info 决定；原登录仍需调用方重试。

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	verificationPagePath   = "/verification"
	verificationResultPath = "/result"
	verificationMaxBody    = 32768
	verificationTimeout    = 180 * time.Second
)

var (
	// ErrVerificationCancelled 表示用户在浏览器验证页里主动取消。
	ErrVerificationCancelled = errors.New("浏览器验证已取消")
	// ErrVerificationExpired 表示浏览器验证页超过 180 秒未完成。
	ErrVerificationExpired = errors.New("浏览器验证已超时，请重新开始")
	// ErrVerificationInvalidConfig 表示腾讯验证码配置不合法（v_type 或 app_id）。
	ErrVerificationInvalidConfig = errors.New("验证码配置无效，请重试")
	// ErrVerificationSDKFailed 表示验证码 SDK 报告加载/校验失败，会话已结束。
	ErrVerificationSDKFailed = errors.New("验证码加载失败，请重新打开验证页面")
)

//go:embed verification_browser_page.html
var verificationBrowserPage []byte

// BrowserVerificationSubmit 提交一次浏览器回执；verifyType 固定为 23。
type BrowserVerificationSubmit func(ctx context.Context, eventID string, verifyType uint32, proof string) error

// BrowserVerification 是一次性回环验证会话。零值不可用，必须用
// NewBrowserVerification。Begin 之后用 Wait 等待终态；Close 可随时撤销。
type BrowserVerification struct {
	eventID string
	appID   string
	submit  BrowserVerificationSubmit

	mu       sync.Mutex
	listener net.Listener
	server   *http.Server
	nonce    string
	origin   string
	done     chan struct{}
	finished bool
	result   error
	timer    *time.Timer

	// sessionCtx 在 Begin 创建、finish 取消，用于撤销已经进入 handleResult
	// 的提交；否则 Close/超时后迟到的浏览器回执仍会被提交。
	sessionCtx    context.Context
	sessionCancel context.CancelFunc

	// timeout 仅测试缩短；生产固定 180 秒。
	timeout time.Duration
}

// NewBrowserVerification 构造会话；eventID 是 get_verify_info 挑战事件，
// appID 是腾讯验证码 AppId，submit 把回执交给 /v4/verify_user_info。
func NewBrowserVerification(eventID, appID string, submit BrowserVerificationSubmit) *BrowserVerification {
	return &BrowserVerification{
		eventID: strings.TrimSpace(eventID),
		appID:   strings.TrimSpace(appID),
		submit:  submit,
		done:    make(chan struct{}),
		timeout: verificationTimeout,
	}
}

var tencentAppIDPattern = regexp.MustCompile(`^[0-9]{1,20}$`)

// Begin 在 127.0.0.1 的随机端口启动验证页，返回带 fragment capability 的 URL。
// URL 含一次性 capability，调用方不得写日志。
func (b *BrowserVerification) Begin() (string, error) {
	if b == nil {
		return "", errors.New("services: 验证会话为空")
	}
	if b.submit == nil {
		return "", errors.New("services: 缺少验证提交器")
	}
	if b.eventID == "" || len(b.eventID) > 4096 {
		return "", errors.New("services: 验证事件无效")
	}
	if !tencentAppIDPattern.MatchString(b.appID) {
		return "", ErrVerificationInvalidConfig
	}
	nonce, err := newVerificationNonce()
	if err != nil {
		return "", err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("services: 无法启动本机验证页: %w", err)
	}
	origin := "http://" + listener.Addr().String()
	sessionCtx, sessionCancel := context.WithCancel(context.Background())

	b.mu.Lock()
	b.listener = listener
	b.nonce = nonce
	b.origin = origin
	b.sessionCtx = sessionCtx
	b.sessionCancel = sessionCancel
	b.server = &http.Server{
		Handler:           http.HandlerFunc(b.handle),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		MaxHeaderBytes:    8192,
	}
	// 回执写出后只关监听，不强行切断正在写的响应；禁用 keep-alive 让连接收尾即关。
	b.server.SetKeepAlivesEnabled(false)
	b.timer = time.AfterFunc(b.timeout, func() { b.finish(ErrVerificationExpired) })
	server := b.server
	b.mu.Unlock()

	go func() {
		// Server.Close 会让 Serve 返回 ErrServerClosed；其他错误也无法再补救。
		_ = server.Serve(listener)
	}()
	return origin + verificationPagePath + "#" + nonce, nil
}

// Wait 等待浏览器回执或上下文取消。返回 nil 表示回执已提交且服务端确认。
func (b *BrowserVerification) Wait(ctx context.Context) error {
	if b == nil {
		return errors.New("services: 验证会话为空")
	}
	select {
	case <-b.done:
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.result
	case <-ctx.Done():
		b.Close()
		return ctx.Err()
	}
}

// Close 撤销会话；重复调用安全。已完成的会话不会被改写终态。
func (b *BrowserVerification) Close() {
	if b == nil {
		return
	}
	b.finish(ErrVerificationCancelled)
}

// finish 关闭监听并记录终态。只有第一次调用生效，返回是否由本次调用结束。
func (b *BrowserVerification) finish(err error) bool {
	b.mu.Lock()
	if b.finished {
		b.mu.Unlock()
		return false
	}
	b.finished = true
	b.result = err
	if b.timer != nil {
		b.timer.Stop()
	}
	listener := b.listener
	cancel := b.sessionCancel
	close(b.done)
	b.mu.Unlock()
	// 先取消会话级 context，让已经进入 handleResult 的提交立即退出；
	// 再只关监听：正在写的 HTTP 响应还能正常发完（SetKeepAlivesEnabled(false)
	// 保证连接随后关闭），避免浏览器收到 EOF。
	if cancel != nil {
		cancel()
	}
	if listener != nil {
		_ = listener.Close()
	}
	return true
}

// handle 路由 GET /verification 与 POST /result；其他请求一律拒绝。
func (b *BrowserVerification) handle(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	origin := b.origin
	nonce := b.nonce
	finished := b.finished
	b.mu.Unlock()
	if finished {
		http.Error(w, "{}", http.StatusConflict)
		return
	}
	if r.Host != strings.TrimPrefix(origin, "http://") {
		http.Error(w, "{}", http.StatusForbidden)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == verificationPagePath:
		b.handlePage(w)
	case r.Method == http.MethodPost && r.URL.Path == verificationResultPath:
		b.handleResult(w, r, origin, nonce)
	default:
		http.Error(w, "{}", http.StatusNotFound)
	}
}

// handlePage 返回内嵌页面，并替换官方 SDK 的 AppId 标记。页面里没有账号数据。
func (b *BrowserVerification) handlePage(w http.ResponseWriter) {
	page := strings.ReplaceAll(string(verificationBrowserPage), "ECHO_CAPTCHA_APP_ID", b.appID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(w, page)
}

type browserVerificationResult struct {
	Event     string   `json:"event"`
	Ret       *float64 `json:"ret"`
	ErrorCode *float64 `json:"errorCode"`
	Ticket    string   `json:"ticket"`
	Randstr   string   `json:"randstr"`
}

// handleResult 校验同源/能力头/内容类型后，把官方 SDK 回执转成
// KGCodeTX|{...} 交给提交器。返回 2xx 只代表本机收下了回执。
func (b *BrowserVerification) handleResult(w http.ResponseWriter, r *http.Request, origin, nonce string) {
	if r.Header.Get("Origin") != origin ||
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Echo-Verification")), []byte(nonce)) != 1 ||
		r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "{}", http.StatusForbidden)
		return
	}
	limited := http.MaxBytesReader(w, r.Body, verificationMaxBody)
	body, err := io.ReadAll(limited)
	if err != nil {
		http.Error(w, "{}", http.StatusRequestEntityTooLarge)
		return
	}
	var result browserVerificationResult
	if err := json.Unmarshal(body, &result); err != nil {
		http.Error(w, "{}", http.StatusBadRequest)
		return
	}
	if result.Event == "ready" {
		writeVerificationJSON(w, http.StatusOK, map[string]any{"accepted": true})
		return
	}
	if result.Ret != nil && *result.Ret == 2 {
		writeVerificationJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		b.finish(ErrVerificationCancelled)
		return
	}
	if (result.ErrorCode != nil && *result.ErrorCode != 0) || strings.HasPrefix(result.Ticket, "trerror_") {
		writeVerificationJSON(w, http.StatusOK, map[string]any{"accepted": false, "sdkError": true})
		b.finish(ErrVerificationSDKFailed)
		return
	}
	if result.Ret == nil || *result.Ret != 0 || result.Ticket == "" || result.Randstr == "" ||
		len(result.Ticket) > 16384 || len(result.Randstr) > 1024 {
		http.Error(w, "{}", http.StatusBadRequest)
		return
	}
	proofJSON, err := json.Marshal(map[string]string{
		"ticket":  result.Ticket,
		"randstr": result.Randstr,
		"txappid": b.appID,
	})
	if err != nil {
		http.Error(w, "{}", http.StatusInternalServerError)
		return
	}
	proof := "KGCodeTX|" + string(proofJSON)
	b.mu.Lock()
	if b.finished {
		terminal := b.result
		b.mu.Unlock()
		writeVerificationTerminal(w, terminal)
		return
	}
	baseCtx := b.sessionCtx
	b.mu.Unlock()
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 30*time.Second)
	defer cancel()
	if err := b.submit(ctx, b.eventID, 23, proof); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			b.mu.Lock()
			terminal := b.result
			b.mu.Unlock()
			if terminal != nil && errors.Is(terminal, ErrVerificationCancelled) {
				writeVerificationTerminal(w, terminal)
				return
			}
		}
		writeVerificationJSON(w, http.StatusOK, map[string]any{"accepted": false, "failure": true})
		return
	}
	// 提交期间 Close/超时可能已经结束会话（提交器若忽略 context 仍可能返回
	// nil）；此时绝不能把成功回执写给浏览器，也不能覆盖已有终态。
	if !b.finish(nil) {
		b.mu.Lock()
		terminal := b.result
		b.mu.Unlock()
		writeVerificationTerminal(w, terminal)
		return
	}
	writeVerificationJSON(w, http.StatusOK, map[string]any{"accepted": true})
}

// writeVerificationTerminal 在会话已结束时把终态回给浏览器。取消与过期
// 都明确标记，成功回执只在 finish(nil) 抢到终态时写。
func writeVerificationTerminal(w http.ResponseWriter, result error) {
	if errors.Is(result, ErrVerificationCancelled) {
		writeVerificationJSON(w, http.StatusOK, map[string]any{"accepted": false, "cancelled": true})
		return
	}
	writeVerificationJSON(w, http.StatusOK, map[string]any{"accepted": false, "failure": true})
}

func writeVerificationJSON(w http.ResponseWriter, status int, payload map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// newVerificationNonce 生成 32 字节随机 capability（base64url，无填充）。
func newVerificationNonce() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", errors.New("services: 无法生成验证随机数")
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}
