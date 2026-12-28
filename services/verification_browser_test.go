package services

// 本机回环验证页测试：页面/回执/取消/超时/配置校验。只使用生成的控制输入，
// 不包含任何真实验证码或其他账号材料。

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordedProof struct {
	eventID string
	typ     uint32
	proof   string
}

func newTestBrowser(t *testing.T, submit BrowserVerificationSubmit) *BrowserVerification {
	t.Helper()
	b := NewBrowserVerification("evt-test", "197787253", submit)
	b.timeout = 2 * time.Second
	return b
}

func splitVerificationURL(t *testing.T, raw string) (origin, nonce string) {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return "http://" + parsed.Host, parsed.Fragment
}

func TestBrowserVerificationPageAndProofSubmission(t *testing.T) {
	var (
		mu      sync.Mutex
		records []recordedProof
	)
	b := newTestBrowser(t, func(_ context.Context, eventID string, typ uint32, proof string) error {
		mu.Lock()
		defer mu.Unlock()
		records = append(records, recordedProof{eventID, typ, proof})
		return nil
	})
	raw, err := b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	origin, nonce := splitVerificationURL(t, raw)
	if len(nonce) != 43 {
		t.Fatalf("capability 长度=%d，期望 43", len(nonce))
	}

	response, err := http.Get(origin + "/verification")
	if err != nil {
		t.Fatal(err)
	}
	page, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("页面状态=%d", response.StatusCode)
	}
	if !strings.Contains(string(page), "turing.captcha.qcloud.com/TJCaptcha.js") {
		t.Fatal("页面应加载官方验证码 SDK")
	}
	if !strings.Contains(string(page), "const appId = '197787253';") {
		t.Fatal("页面应写入 AppId")
	}
	if strings.Contains(string(page), "ECHO_CAPTCHA_APP_ID") {
		t.Fatal("AppId 占位符未被替换")
	}

	body := `{"ret":0,"ticket":"generated-ticket","randstr":"generated-rand"}` + "\n"
	request, err := http.NewRequest(http.MethodPost, origin+"/result", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", origin)
	request.Header.Set("X-Echo-Verification", nonce)
	request.Header.Set("Content-Type", "application/json")
	result, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	result.Body.Close()
	if result.StatusCode != http.StatusOK {
		t.Fatalf("回执状态=%d", result.StatusCode)
	}
	if err := b.Wait(context.Background()); err != nil {
		t.Fatalf("Wait=%v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(records) != 1 {
		t.Fatalf("提交次数=%d", len(records))
	}
	if records[0].eventID != "evt-test" || records[0].typ != 23 {
		t.Fatalf("提交参数=%+v", records[0])
	}
	if !strings.HasPrefix(records[0].proof, "KGCodeTX|") ||
		!strings.Contains(records[0].proof, `"ticket":"generated-ticket"`) ||
		!strings.Contains(records[0].proof, `"randstr":"generated-rand"`) ||
		!strings.Contains(records[0].proof, `"txappid":"197787253"`) {
		t.Fatalf("proof=%q", records[0].proof)
	}
}

func TestBrowserVerificationRejectsForeignOriginAndNonce(t *testing.T) {
	submitted := 0
	b := newTestBrowser(t, func(context.Context, string, uint32, string) error {
		submitted++
		return nil
	})
	raw, err := b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	origin, nonce := splitVerificationURL(t, raw)
	body := `{"ret":0,"ticket":"t","randstr":"r"}`

	for _, tc := range []struct {
		name   string
		origin string
		nonce  string
	}{
		{"foreign origin", "http://evil.invalid", nonce},
		{"wrong nonce", origin, "wrong"},
	} {
		request, _ := http.NewRequest(http.MethodPost, origin+"/result", strings.NewReader(body))
		request.Header.Set("Origin", tc.origin)
		request.Header.Set("X-Echo-Verification", tc.nonce)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Fatalf("%s 状态=%d，期望 403", tc.name, response.StatusCode)
		}
	}
	if submitted != 0 {
		t.Fatalf("非法来源不应提交，实际 %d", submitted)
	}
}

func TestBrowserVerificationCancelledAndExpired(t *testing.T) {
	b := newTestBrowser(t, func(context.Context, string, uint32, string) error { return nil })
	raw, err := b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	origin, nonce := splitVerificationURL(t, raw)
	request, _ := http.NewRequest(http.MethodPost, origin+"/result", strings.NewReader(`{"ret":2}`))
	request.Header.Set("Origin", origin)
	request.Header.Set("X-Echo-Verification", nonce)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if err := b.Wait(context.Background()); !errors.Is(err, ErrVerificationCancelled) {
		t.Fatalf("取消 Wait=%v", err)
	}

	b = newTestBrowser(t, func(context.Context, string, uint32, string) error { return nil })
	b.timeout = 30 * time.Millisecond
	if _, err := b.Begin(); err != nil {
		t.Fatal(err)
	}
	if err := b.Wait(context.Background()); !errors.Is(err, ErrVerificationExpired) {
		t.Fatalf("超时 Wait=%v", err)
	}
}

func TestBrowserVerificationRejectsInvalidAppID(t *testing.T) {
	for _, appID := range []string{"", "abc", "123456789012345678901"} {
		b := NewBrowserVerification("evt", appID, func(context.Context, string, uint32, string) error { return nil })
		if _, err := b.Begin(); !errors.Is(err, ErrVerificationInvalidConfig) {
			t.Fatalf("appID=%q err=%v", appID, err)
		}
	}
}

func TestBrowserVerificationSubmitFailureKeepsSessionOpen(t *testing.T) {
	var calls int
	b := newTestBrowser(t, func(context.Context, string, uint32, string) error {
		calls++
		return errors.New("business(30791): 请求失败")
	})
	raw, err := b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	origin, nonce := splitVerificationURL(t, raw)
	body := `{"ret":0,"ticket":"t","randstr":"r"}`
	request, _ := http.NewRequest(http.MethodPost, origin+"/result", strings.NewReader(body))
	request.Header.Set("Origin", origin)
	request.Header.Set("X-Echo-Verification", nonce)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	_ = json.NewDecoder(response.Body).Decode(&payload)
	response.Body.Close()
	if payload["failure"] != true {
		t.Fatalf("失败回包=%v", payload)
	}
	if calls != 1 {
		t.Fatalf("提交次数=%d", calls)
	}
	// 会话仍可用于页面重试；Wait 不应已经返回。
	select {
	case <-b.done:
		t.Fatal("提交失败不应结束会话")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestBrowserVerificationCloseCancelsInflightSubmit(t *testing.T) {
	submitted := make(chan struct{})
	cancelled := make(chan error, 1)
	b := newTestBrowser(t, func(ctx context.Context, _ string, _ uint32, _ string) error {
		close(submitted)
		<-ctx.Done()
		cancelled <- ctx.Err()
		return ctx.Err()
	})
	raw, err := b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	origin, nonce := splitVerificationURL(t, raw)
	body := `{"ret":0,"ticket":"t","randstr":"r"}`
	request, _ := http.NewRequest(http.MethodPost, origin+"/result", strings.NewReader(body))
	request.Header.Set("Origin", origin)
	request.Header.Set("X-Echo-Verification", nonce)
	request.Header.Set("Content-Type", "application/json")

	type responseResult struct {
		status  int
		payload map[string]any
		err     error
	}
	responseCh := make(chan responseResult, 1)
	go func() {
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			responseCh <- responseResult{err: err}
			return
		}
		defer response.Body.Close()
		var payload map[string]any
		_ = json.NewDecoder(response.Body).Decode(&payload)
		responseCh <- responseResult{status: response.StatusCode, payload: payload}
	}()

	select {
	case <-submitted:
	case <-time.After(3 * time.Second):
		t.Fatal("提交回调未被调用")
	}
	b.Close()
	if err := b.Wait(context.Background()); !errors.Is(err, ErrVerificationCancelled) {
		t.Fatalf("Wait=%v", err)
	}
	select {
	case err := <-cancelled:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("回调 context=%v，期望取消", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close 后提交回调没有收到取消")
	}
	select {
	case got := <-responseCh:
		if got.err != nil {
			t.Fatalf("回执请求失败: %v", got.err)
		}
		if got.status != http.StatusOK {
			t.Fatalf("回执状态=%d", got.status)
		}
		if got.payload["accepted"] == true {
			t.Fatalf("取消后不应写成功回执: %v", got.payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("等待回执响应超时")
	}
}

func TestBrowserVerificationSDKErrorEndsSession(t *testing.T) {
	submitted := false
	b := newTestBrowser(t, func(context.Context, string, uint32, string) error {
		submitted = true
		return errors.New("不应提交")
	})
	raw, err := b.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	origin, nonce := splitVerificationURL(t, raw)
	request, _ := http.NewRequest(http.MethodPost, origin+"/result",
		strings.NewReader(`{"ret":0,"errorCode":1}`))
	request.Header.Set("Origin", origin)
	request.Header.Set("X-Echo-Verification", nonce)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	_ = json.NewDecoder(response.Body).Decode(&payload)
	response.Body.Close()
	if payload["sdkError"] != true {
		t.Fatalf("SDK 错误回包=%v", payload)
	}
	if err := b.Wait(context.Background()); !errors.Is(err, ErrVerificationSDKFailed) {
		t.Fatalf("Wait=%v，期望 SDK 错误终态", err)
	}
	if submitted {
		t.Fatal("SDK 错误不应调用提交")
	}
}
