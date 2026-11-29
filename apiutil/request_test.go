package apiutil

import (
	"context"
	"net"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"probe/apierr"
)

func fixtureIdentity() Identity {
	return Identity{MID: "fixture-mid", DFID: "fixture-dfid"}
}

func fixtureAccount() Identity {
	return Identity{UserID: 123, Token: "fixture-token", T1: "fixture-t1", MID: "fixture-mid", DFID: "fixture-dfid"}
}

func newTestClient(t *testing.T) *Client {
	t.Helper()
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// 默认参数/header 装配逐字段断言（对齐 request.rs:524-658）。
func TestAssembleDefaults(t *testing.T) {
	c := newTestClient(t)
	req, apiErr := c.AssembleRequest(fixtureAccount(), Endpoint{
		Origin: OriginGateway, Path: "/v1/test", Method: http.MethodPost,
		Router: "route.service.kugou.com",
		Params: map[string]string{"appid": "201", "custom": "value"},
		Body:   []byte(`{"a":1}`),
	})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if req.Method != http.MethodPost || req.Host != defaultBaseURL || req.Path != "/v1/test" {
		t.Fatalf("unexpected request line: %s %s%s", req.Method, req.Host, req.Path)
	}
	p := req.Parameters
	for key, want := range map[string]string{
		"appid": "201", // 端点参数覆盖默认
		"clientver": "11440", "dfid": "fixture-dfid", "mid": "fixture-mid",
		"uuid": "-", "token": "fixture-token", "userid": "123", "custom": "value",
	} {
		if p[key] != want {
			t.Errorf("param %s = %q, want %q", key, p[key], want)
		}
	}
	if p["clienttime"] == "" {
		t.Error("missing clienttime")
	}
	if p["signature"] == "" {
		t.Error("missing signature")
	}
	if got, want := p["signature"], SignatureAndroid(p, []byte(`{"a":1}`)); got != want {
		// 注意：签名是在插入 signature 之前计算的，此处仅验证非空与长度。
		if len(got) != 32 {
			t.Fatalf("signature not md5 hex: %q", got)
		}
	}
	if got := req.Headers.Get("User-Agent"); got != defaultUA {
		t.Errorf("UA = %q", got)
	}
	if got := req.Headers.Get("dfid"); got != "fixture-dfid" {
		t.Errorf("dfid header = %q", got)
	}
	if got := req.Headers.Get("mid"); got != "fixture-mid" {
		t.Errorf("mid header = %q", got)
	}
	if got := req.Headers.Get("clienttime"); got != p["clienttime"] {
		t.Errorf("clienttime header = %q, want %q", got, p["clienttime"])
	}
	if got := req.Headers.Get("x-router"); got != "route.service.kugou.com" {
		t.Errorf("x-router = %q", got)
	}
	if got := req.Headers.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := req.Query.Get("custom"); got != "value" {
		t.Errorf("query custom = %q", got)
	}
}

// 端点 UA / Content-Type 覆盖，header 顺序不敏感。
func TestAssembleHeaderOverrides(t *testing.T) {
	c := newTestClient(t)
	req, apiErr := c.AssembleRequest(fixtureIdentity(), Endpoint{
		Origin: OriginGateway, Path: "/p", Method: http.MethodGet,
		Body: []byte("x"),
		Headers: map[string]string{
			"user-agent":   "custom-UA",
			"content-type": "application/octet-stream",
			"x-extra":      "extra",
		},
	})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if req.Headers.Get("User-Agent") != "custom-UA" {
		t.Errorf("UA override failed: %q", req.Headers.Get("User-Agent"))
	}
	if req.Headers.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("Content-Type override failed: %q", req.Headers.Get("Content-Type"))
	}
	if req.Headers.Get("x-extra") != "extra" {
		t.Errorf("extra header lost: %q", req.Headers.Get("x-extra"))
	}
}

// 签名选择规则（request.rs:553-563）：QrLogin/DeviceLogout/SumComment 用 web。
func TestSignatureSelection(t *testing.T) {
	c := newTestClient(t)
	for _, tt := range []struct {
		origin Origin
		web    bool
	}{
		{OriginQrLogin, true}, {OriginDeviceLogout, true}, {OriginSumComment, true},
		{OriginGateway, false}, {OriginTracker, false}, {OriginLyrics, false},
	} {
		req, apiErr := c.AssembleRequest(fixtureIdentity(), Endpoint{Origin: tt.origin, Path: "/p"})
		if apiErr != nil {
			t.Fatalf("%s: %v", tt.origin, apiErr)
		}
		// 重新计算：装配时 signature 是插入前算出的，所以去掉 signature 再算。
		params := map[string]string{}
		for k, v := range req.Parameters {
			if k != "signature" {
				params[k] = v
			}
		}
		var want string
		if tt.web {
			want = SignatureWeb(params, nil)
		} else {
			want = SignatureAndroid(params, nil)
		}
		if req.Parameters["signature"] != want {
			t.Errorf("%s signature mismatch: got %q want %q", tt.origin, req.Parameters["signature"], want)
		}
	}
}

// origin→host 映射全覆盖（request.rs:594-617）。
func TestOriginHostMapping(t *testing.T) {
	c := newTestClient(t)
	want := map[Origin]string{
		OriginLyrics:          "https://lyrics.kugou.com",
		OriginRelationUser:    "https://relationuser.kugou.com",
		OriginClimax:          "https://expendablekmrcdn.kugou.com",
		OriginArtistImages:    "https://expendablekmr.kugou.com",
		OriginEffectsCatalog:  "http://mobilecdngz.kugou.com",
		OriginMcloud:          "https://mcloudservice.kugou.com",
		OriginVideoCollect:    "https://collectservice.kugou.com",
		OriginGateway:         defaultBaseURL,
		OriginDeviceLogout:    defaultBaseURL,
		OriginSumComment:      defaultBaseURL,
		OriginTracker:         "https://trackercdngz.kugou.com",
		OriginVerification:    "https://verifyservice.kugou.com",
		OriginUserService:     "https://userservice.kugou.com",
		OriginRegistration:    "https://userservice.kugou.com",
		OriginQrLogin:         "https://login-user.kugou.com",
		OriginVip:             "https://kugouvip.kugou.com",
		OriginConceptUserInfo: "https://userinfoservice.kugou.com",
		OriginLoginRetry:      "https://loginserviceretry.kugou.com",
	}
	for origin, host := range want {
		req, apiErr := c.AssembleRequest(fixtureIdentity(), Endpoint{Origin: origin, Path: "/x"})
		if apiErr != nil {
			t.Errorf("%s: %v", origin, apiErr)
			continue
		}
		if req.Host != host {
			t.Errorf("%s host = %q, want %q", origin, req.Host, host)
		}
	}
	if _, apiErr := c.AssembleRequest(fixtureIdentity(), Endpoint{Origin: Origin("bogus")}); apiErr == nil {
		t.Error("unknown origin must fail")
	}
}

// 身份完整性校验（request.rs:515-521）。
func TestValidateIdentity(t *testing.T) {
	cases := []struct {
		name string
		id   Identity
		bad  bool
	}{
		{"device only", Identity{MID: "m", DFID: "d"}, false},
		{"account", fixtureAccount(), false},
		{"missing mid", Identity{DFID: "d"}, true},
		{"missing dfid", Identity{MID: "m"}, true},
		{"token without user", Identity{MID: "m", DFID: "d", Token: "t"}, true},
		{"user without token", Identity{MID: "m", DFID: "d", UserID: 1}, true},
		{"t1 without user", Identity{MID: "m", DFID: "d", T1: "t1"}, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t)
			_, apiErr := c.AssembleRequest(tt.id, Endpoint{Origin: OriginGateway})
			if tt.bad && apiErr == nil {
				t.Fatal("expected input error")
			}
			if !tt.bad && apiErr != nil {
				t.Fatalf("unexpected error: %v", apiErr)
			}
		})
	}
}

func TestAuthenticationModeApply(t *testing.T) {
	got := fixtureAccount().Apply(DeviceOnly)
	if got.UserID != 0 || got.Token != "" || got.T1 != "" || got.MID != "fixture-mid" {
		t.Fatalf("Apply(DeviceOnly) = %+v", got)
	}
}

func TestTimeoutAndTransportPort(t *testing.T) {
	c := newTestClient(t)
	for _, s := range []float64{0, 2, 300, 0.2} {
		if !c.SetTimeoutSeconds(s) {
			t.Fatalf("SetTimeoutSeconds(%v) rejected", s)
		}
	}
	nan, inf := math.NaN(), math.Inf(1)
	for _, s := range []float64{-1, 301, 1e9, nan, inf} {
		if c.SetTimeoutSeconds(s) {
			t.Fatalf("SetTimeoutSeconds(%v) accepted", s)
		}
	}
	if c.SetTransportPort(0) {
		t.Fatal("port 0 must be rejected")
	}
	if !c.SetTransportPort(8080) {
		t.Fatal("valid port rejected")
	}
	if got := c.timeoutDuration(); got != 200*time.Millisecond {
		t.Fatalf("unexpected timeout %v", got)
	}
}

// 登录过期 / 挑战 / HTTP 失败分支（request.rs:894-940）。
func TestAuthenticationExpiration(t *testing.T) {
	for _, tt := range []struct {
		body string
		code *int64
	}{
		{`{"error_code":20018,"data":"expired"}`, int64Ptr(20018)},
		{`{"error_code":"20018"}`, int64Ptr(20018)},
		{`{"msg":"用户登录已过期，请重新登录"}`, int64Ptr(0)}, // 消息命中，code 不存在（用 0 标记需报错但无 code）
		{`{"error_code":20010,"msg":"permission denied"}`, nil},
		{`{"error_code":20028,"ssaCode":"event"}`, nil},
		{`{"status":1,"data":{"error_code":20018}}`, nil},
		{`{"msg":"login failed"}`, nil},
		{`not JSON`, nil},
	} {
		got := authenticationExpiration([]byte(tt.body))
		if tt.code == nil {
			if got != nil {
				t.Errorf("%s: unexpected %+v", tt.body, got)
			}
			continue
		}
		if got == nil || got.Kind != apierr.KindAuthentication {
			t.Errorf("%s: got %+v", tt.body, got)
			continue
		}
		if *tt.code == 0 {
			if got.Code != nil {
				t.Errorf("%s: code should be absent, got %v", tt.body, *got.Code)
			}
		} else if got.Code == nil || *got.Code != *tt.code {
			t.Errorf("%s: got %+v", tt.body, got)
		}
	}
}

func TestReceiveBranchesOverLoopback(t *testing.T) {
	// 通过本地回环 HTTP 服务器驱动 receive 的各分支，验证诊断字段与脱敏。
	for _, tt := range []struct {
		name       string
		status     string
		body       string
		wantKind   string
		wantPhase  string
		wantStatus *uint16
	}{
		{"http failure", "503 Unavailable", "response-secret", apierr.KindHTTP, "response_status", uint16Ptr(503)},
		{"login expired", "200 OK", `{"error_code":20018}`, apierr.KindAuthentication, "response_status", uint16Ptr(200)},
		{"challenge", "200 OK", `{"status":0,"error_code":20028,"ssaCode":"body-event"}`, apierr.KindChallenge, "response_status", uint16Ptr(200)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := startOneShotServer(t, "HTTP/1.1 "+tt.status+"\r\nContent-Length: "+strconvI(len(tt.body))+"\r\nConnection: close\r\n\r\n"+tt.body)
			defer srv.Close()
			c, err := NewClient()
			if err != nil {
				t.Fatal(err)
			}
			if !c.SetTransportPort(uint16(srv.port)) {
				t.Fatal("set transport port")
			}
			_, err = c.RequestEndpoint(context.Background(), fixtureIdentity(), Endpoint{
				Origin: OriginEffectsCatalog, Path: "/diagnostic-test",
			})
			if err == nil {
				t.Fatal("expected error")
			}
			apiErr, ok := err.(*apierr.ApiError)
			if !ok {
				t.Fatalf("unexpected error type %T: %v", err, err)
			}
			if apiErr.Kind != tt.wantKind {
				t.Fatalf("kind = %q, want %q (%v)", apiErr.Kind, tt.wantKind, apiErr)
			}
			if apiErr.Diagnostics == nil || apiErr.Diagnostics.Phase != tt.wantPhase {
				t.Fatalf("diagnostics = %+v", apiErr.Diagnostics)
			}
			if tt.wantStatus != nil && (apiErr.Diagnostics.HTTPStatus == nil || *apiErr.Diagnostics.HTTPStatus != *tt.wantStatus) {
				t.Fatalf("http status = %v", apiErr.Diagnostics.HTTPStatus)
			}
			// 错误中绝不携带响应体；业务 code 是允许输出的非凭证字段。
			if strings.Contains(apiErr.Error(), "secret") {
				t.Fatalf("error leaked content: %v", apiErr)
			}
		})
	}
}

// 超限响应体走 limit 分支。
func TestReceiveBodyLimit(t *testing.T) {
	body := strings.Repeat("x", maxBodyBytes+1)
	srv := startOneShotServer(t, "HTTP/1.1 200 OK\r\nContent-Length: "+strconvI(len(body))+"\r\nConnection: close\r\n\r\n"+body)
	defer srv.Close()
	c, _ := NewClient()
	c.SetTransportPort(uint16(srv.port))
	_, err := c.RequestEndpoint(context.Background(), fixtureIdentity(), Endpoint{Origin: OriginEffectsCatalog, Path: "/big"})
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindLimit {
		t.Fatalf("expected limit error, got %T %v", err, err)
	}
	if apiErr.Diagnostics == nil || apiErr.Diagnostics.Phase != "response_body" {
		t.Fatalf("diagnostics = %+v", apiErr.Diagnostics)
	}
}

// 超时分类：服务器接受连接但不回包。
func TestReceiveTimeout(t *testing.T) {
	srv := startHangingServer(t)
	defer srv.Close()
	c, _ := NewClient()
	c.SetTransportPort(uint16(srv.port))
	c.SetTimeoutSeconds(0.2)
	started := time.Now()
	_, err := c.RequestEndpoint(context.Background(), fixtureIdentity(), Endpoint{Origin: OriginEffectsCatalog, Path: "/slow"})
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindTransport || apiErr.Transport == nil || *apiErr.Transport != apierr.ClassTimeout {
		t.Fatalf("expected timeout transport error, got %T %v", err, err)
	}
	if time.Since(started) > 2*time.Second {
		t.Fatal("timeout took too long")
	}
}

// 拒绝连接分类：保留一个未监听端口。
func TestRefusedConnectionClassification(t *testing.T) {
	srv := startOneShotServer(t, "")
	port := srv.port
	srv.Close()
	c, _ := NewClient()
	c.SetTransportPort(uint16(port))
	c.SetTimeoutSeconds(0.5)
	_, err := c.RequestEndpoint(context.Background(), fixtureIdentity(), Endpoint{Origin: OriginEffectsCatalog, Path: "/refused"})
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindTransport || apiErr.Transport == nil || *apiErr.Transport != apierr.ClassConnect {
		t.Fatalf("expected connect transport error, got %T %v", err, err)
	}
	if apiErr.Diagnostics == nil || apiErr.Diagnostics.IOKind == nil || *apiErr.Diagnostics.IOKind != "connection_refused" {
		t.Fatalf("diagnostics = %+v", apiErr.Diagnostics)
	}
	if strings.Contains(apiErr.Error(), "127.0.0.1") {
		t.Fatalf("error leaked address: %v", apiErr)
	}
}

func TestDecodeAndSuccess(t *testing.T) {
	if err := Success(1, 0); err != nil {
		t.Fatal(err)
	}
	if err := Success(0, 20010); err == nil {
		t.Fatal("business failure expected")
	}
	var ack struct {
		Status uint32 `json:"status"`
	}
	if err := Decode([]byte(`{"status":1,"error_code":0}`), &ack); err != nil || ack.Status != 1 {
		t.Fatalf("Decode = %+v, err=%v", ack, err)
	}
	if err := Decode([]byte(`{"error_code":20018}`), &ack); err == nil {
		t.Fatal("expired response must be rejected by Decode")
	}
}

func TestRetryAfter(t *testing.T) {
	if got := parseRetryAfter(" 12 "); got == nil || *got != 12 {
		t.Fatalf("parseRetryAfter = %v", got)
	}
	for _, s := range []string{"", "abc", "-1"} {
		if got := parseRetryAfter(s); got != nil {
			t.Fatalf("parseRetryAfter(%q) = %v, want nil", s, got)
		}
	}
}

// 小工具：本地回环单发 HTTP 服务器。
type oneShotServer struct {
	port int
	ln   interface{ Close() error }
}

func startOneShotServer(t *testing.T, reply string) *oneShotServer {
	t.Helper()
	ln, port := listenLoopback(t)
	go func() {
		conn, err := acceptWithDeadline(ln, 3*time.Second)
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 4096)
		conn.Read(buf)
		if reply != "" {
			conn.Write([]byte(reply))
		}
	}()
	return &oneShotServer{port: port, ln: ln}
}

func startHangingServer(t *testing.T) *oneShotServer {
	t.Helper()
	ln, port := listenLoopback(t)
	go func() {
		conn, err := acceptWithDeadline(ln, 3*time.Second)
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 4096)
		conn.Read(buf)
		time.Sleep(2 * time.Second)
	}()
	return &oneShotServer{port: port, ln: ln}
}

func (s *oneShotServer) Close() error { return s.ln.Close() }

func int64Ptr(n int64) *int64    { return &n }
func uint16Ptr(n uint16) *uint16 { return &n }

// listenLoopback 监听本地回环的临时端口，返回 listener 与端口。
func listenLoopback(t *testing.T) (net.Listener, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln, ln.Addr().(*net.TCPAddr).Port
}

// acceptWithDeadline 在 deadline 前接受一个连接；超时返回错误。
func acceptWithDeadline(ln net.Listener, timeout time.Duration) (net.Conn, error) {
	type acceptResult struct {
		conn net.Conn
		err  error
	}
	result := make(chan acceptResult, 1)
	go func() {
		conn, err := ln.Accept()
		result <- acceptResult{conn, err}
	}()
	select {
	case r := <-result:
		return r.conn, r.err
	case <-time.After(timeout):
		return nil, net.ErrClosed
	}
}
