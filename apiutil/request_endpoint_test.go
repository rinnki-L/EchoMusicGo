package apiutil

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"

	"probe/apierr"
)

func endpointIdentity() Identity {
	return Identity{UserID: 7, Token: "tok", MID: "mid", DFID: "dfid", UUID: "-"}
}

// 防的回归：默认请求不再带签名/身份头，或响应体/状态未正确回传。
func TestRequestEndpointSuccessShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/test" || r.Method != http.MethodPost {
			t.Errorf("path/method=%s %s", r.URL.Path, r.Method)
		}
		q := r.URL.Query()
		if q.Get("appid") != "3116" || q.Get("mid") != "mid" || q.Get("dfid") != "dfid" ||
			q.Get("userid") != "7" || q.Get("token") != "tok" ||
			q.Get("signature") == "" || q.Get("p") != "1" {
			t.Errorf("query=%v", q)
		}
		if r.Header.Get("x-router") != "router.example" || r.Header.Get("dfid") != "dfid" {
			t.Errorf("headers=%v", r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"q":1}` {
			t.Errorf("body=%s", body)
		}
		_, _ = w.Write([]byte(`{"status":1,"error_code":0}`))
	}))
	defer srv.Close()
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	c.baseURL = srv.URL
	ep := Endpoint{Origin: OriginGateway, Path: "/v1/test", Router: "router.example", Method: http.MethodPost,
		Params: map[string]string{"p": "1"}, Body: []byte(`{"q":1}`)}
	resp, err := c.RequestEndpointWithMetadata(context.Background(), endpointIdentity(), ep)
	if err != nil {
		t.Fatal(err)
	}
	if resp.HTTPStatus != 200 || string(resp.Bytes) != `{"status":1,"error_code":0}` || resp.RequestParameters["signature"] == "" {
		t.Fatalf("resp=%+v", resp)
	}
	body, err := c.RequestEndpoint(context.Background(), endpointIdentity(), ep)
	if err != nil || string(body) != string(resp.Bytes) {
		t.Fatalf("RequestEndpoint=%s,%v", body, err)
	}
}

// 防的回归：HTTP 失败/retry-after/登录过期/挑战的优先级与安全错误分类被改乱。
func TestReceiveFailurePriority(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		header    http.Header
		body      string
		kind      string
		code      *int64
		challenge bool
		retry     bool
	}{
		{"http500", 500, http.Header{"Retry-After": {"12"}}, `{}`, apierr.KindHTTP, ptrInt64(500), false, true},
		{"login-expired", 200, nil, `{"status":0,"error_code":20018}`, apierr.KindAuthentication, ptrInt64(20018), false, false},
		{"challenge", 200, http.Header{"Ssa-Code": {"evt-1"}}, `{"status":0,"error_code":20028}`, apierr.KindChallenge, ptrInt64(20028), true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, vs := range tc.header {
					for _, v := range vs {
						w.Header().Add(k, v)
					}
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c, _ := NewClient()
			c.baseURL = srv.URL
			_, err := c.RequestEndpoint(context.Background(), endpointIdentity(), Endpoint{Origin: OriginGateway, Path: "/x"})
			e, ok := err.(*apierr.ApiError)
			if !ok || e.Kind != tc.kind {
				t.Fatalf("err=%v，期望 kind=%s", err, tc.kind)
			}
			if tc.code != nil && (e.Code == nil || *e.Code != *tc.code) {
				t.Fatalf("code=%v，期望 %d", e.Code, *tc.code)
			}
			if tc.challenge && (e.Challenge == nil || e.Challenge.EventID != "evt-1") {
				t.Fatalf("challenge=%+v", e.Challenge)
			}
			if tc.retry && (e.RetryAfterSeconds == nil || *e.RetryAfterSeconds != 12) {
				t.Fatalf("retry-after=%v", e.RetryAfterSeconds)
			}
		})
	}
}

// 防的回归：超时/代理设置边界被放宽，或 AssembleRequest 接受半吊子身份。
func TestClientSettingsAndValidation(t *testing.T) {
	c, _ := NewClient()
	for _, v := range []float64{-1, 301, math.Inf(1), math.Inf(-1), math.NaN()} {
		if c.SetTimeoutSeconds(v) {
			t.Errorf("SetTimeoutSeconds(%v) 应拒绝", v)
		}
	}
	if !c.SetTimeoutSeconds(0) || !c.SetTimeoutSeconds(300) {
		t.Fatal("0/300 应接受")
	}
	if c.SetTransportPort(0) {
		t.Fatal("port=0 应拒绝")
	}
	if !c.SetTransportPort(12345) {
		t.Fatal("非零端口应接受")
	}
	if c.SetTransportPort(0) {
		t.Fatal("再次 port=0 应拒绝")
	}

	badIDs := []Identity{
		{MID: "", DFID: "d"},
		{MID: "m", DFID: ""},
		{UserID: 1, MID: "m", DFID: "d"},
		{Token: "t", MID: "m", DFID: "d"},
		{UserID: 0, Token: "", T1: "t1", MID: "m", DFID: "d"},
	}
	for _, id := range badIDs {
		if _, err := c.AssembleRequest(id, Endpoint{Origin: OriginGateway, Path: "/x"}); err == nil ||
			err.Kind != apierr.KindInput {
			t.Errorf("身份 %+v 应 input 错误: %v", id, err)
		}
	}
	if _, err := c.AssembleRequest(endpointIdentity(), Endpoint{Origin: "bogus", Path: "/x"}); err == nil {
		t.Fatal("未知 origin 应报错")
	}
	req, err := c.AssembleRequest(endpointIdentity(), Endpoint{Origin: OriginGateway, Path: "/x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(req.URL(), "http") || req.Method != http.MethodGet {
		t.Fatalf("req=%+v", req)
	}
}

// 防的回归：Apply 在非当前账号模式下没清 token/userid/t1，把账号凭证带到独立设备请求。
func TestIdentityApplyModes(t *testing.T) {
	id := endpointIdentity()
	id.T1 = "t1"
	if got := id.Apply(CurrentAccount); got.Token != "tok" || got.UserID != 7 || got.T1 != "t1" {
		t.Fatalf("当前账号不应清空: %+v", got)
	}
	for _, mode := range []AuthenticationMode{DeviceOnly, IndependentDevice} {
		got := id.Apply(mode)
		if got.Token != "" || got.UserID != 0 || got.T1 != "" || got.MID != "mid" || got.DFID != "dfid" {
			t.Fatalf("mode=%v 清空错误: %+v", mode, got)
		}
	}
}

// 防的回归：Decode 未拦截 20018，或 retry-after/IO 分类读错误文本。
func TestDecodeAndErrorHelpers(t *testing.T) {
	var v map[string]any
	if err := Decode([]byte(`{"status":0,"error_code":20018}`), &v); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindAuthentication {
		t.Fatalf("Decode 应拦截登录过期: %v", err)
	}
	if err := Decode([]byte(`{"a":1}`), &v); err != nil || v["a"] == nil {
		t.Fatalf("正常解码失败: %v %v", v, err)
	}
	for _, tc := range []struct {
		in   string
		want *uint64
	}{{"", nil}, {" 12 ", ptrUint64(12)}, {"-1", nil}, {"1.5", nil}} {
		got := parseRetryAfter(tc.in)
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("parseRetryAfter(%q)=%v", tc.in, got)
		}
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{syscall.ECONNREFUSED, "connection_refused"},
		{syscall.ECONNRESET, "connection_reset"},
		{syscall.EPIPE, "broken_pipe"},
		{errors.New("other"), "other"},
	} {
		if got := ioKind(tc.err); got != tc.want {
			t.Errorf("ioKind(%v)=%q，期望 %q", tc.err, got, tc.want)
		}
	}
	if got := classifyTransportError(context.DeadlineExceeded, "x", apierr.RequestDiagnostics{}); got.Kind != apierr.KindTransport || got.Transport == nil || *got.Transport != apierr.ClassTimeout {
		t.Fatalf("deadline 应 timeout: %+v", got)
	}
}

func ptrInt64(v int64) *int64    { return &v }
func ptrUint64(v uint64) *uint64 { return &v }
