package verify_user_info

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	calls int
	ep    apiutil.Endpoint
	id    apiutil.Identity
	raw   []byte
	err   error
}

func (c *recordedClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.calls++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func successRaw(t *testing.T) []byte {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"status": 1, "error_code": 0})
	return b
}

// TestExecuteWithFingerprintVerifyType32 钉住 v_type=32 的请求装配
// （verify_user_info.rs:119-144）：code 信封 + body.code，无 verifycode。
func TestExecuteWithFingerprintVerifyType32(t *testing.T) {
	id := apiutil.Identity{UserID: 123, Token: "t", MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw(t)}
	fp := apiutil.Fingerprint{SID: "SID-B64", EDT: "EDT-B64"}
	got, err := ExecuteWithFingerprint(context.Background(), c, id,
		Query{EventID: "ev-1", VerifyType: 32, Proof: "123456"}, fp)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Acknowledged {
		t.Fatalf("应确认成功: %+v", got)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginVerification || ep.Path != "/v4/verify_user_info" ||
		ep.Method != http.MethodPost || ep.Router != "" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Params["clientver"] != "11510" {
		t.Fatalf("clientver 应为 11510，实际 %q", ep.Params["clientver"])
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"eventid": "ev-1", "userid": float64(123), "platid": float64(2),
		"v_type": float64(32), "wasm": float64(1), "i": "",
		"sid": "SID-B64", "edt": "EDT-B64", "code": "123456",
	}
	for key, value := range want {
		if body[key] != value {
			t.Fatalf("body[%s]=%v，期望 %v（body=%v）", key, body[key], value, body)
		}
	}
	if _, present := body["verifycode"]; present {
		t.Fatal("v_type=32 不应带 verifycode")
	}
	pk, ok := body["pk"].(string)
	if !ok || len(pk) != 256 || strings.ToLower(pk) != pk {
		t.Fatalf("pk 应为 256 字符小写 hex，实际 %q", pk)
	}
	params, ok := body["params"].(string)
	if !ok || params == "" {
		t.Fatalf("params 应为非空 hex，实际 %q", params)
	}
}

// TestExecuteWithFingerprintVerifyType23 钉住 v_type=23：空信封 + body.verifycode，
// 无 code 字段（verify_user_info.rs:119-130）。
func TestExecuteWithFingerprintVerifyType23(t *testing.T) {
	id := apiutil.Identity{UserID: 123, Token: "t", MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw(t)}
	fp := apiutil.Fingerprint{SID: "S", EDT: "E"}
	if _, err := ExecuteWithFingerprint(context.Background(), c, id,
		Query{EventID: "ev-2", VerifyType: 23, Proof: "7788"}, fp); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["verifycode"] != "7788" {
		t.Fatalf("verifycode 不符: %v", body["verifycode"])
	}
	if _, present := body["code"]; present {
		t.Fatal("v_type=23 不应带 code")
	}
}

// TestExecuteGeneratesFingerprint 走注册表同款入口：Execute 自己生成 SID/EDT。
func TestExecuteGeneratesFingerprint(t *testing.T) {
	id := apiutil.Identity{UserID: 5, Token: "t", MID: "mid", DFID: "dfid", RenderFingerprint: "fp"}
	c := &recordedClient{raw: successRaw(t)}
	if _, err := Execute(context.Background(), c, id, Query{EventID: "ev", VerifyType: 32, Proof: "1"}); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	sid, ok := body["sid"].(string)
	if !ok {
		t.Fatalf("sid 缺失: %v", body)
	}
	rawSID, err := base64.StdEncoding.DecodeString(sid)
	if err != nil || len(rawSID) != 256 {
		t.Fatalf("sid 应为 RSA-2048 密文: len=%d err=%v", len(rawSID), err)
	}
	edt, _ := body["edt"].(string)
	rawEDT, err := base64.StdEncoding.DecodeString(edt)
	if err != nil || len(rawEDT) == 0 || len(rawEDT)%16 != 0 {
		t.Fatalf("edt 应为 AES 分组密文: len=%d err=%v", len(rawEDT), err)
	}
}

// TestExecuteValidationNoRequest 对齐 verify_user_info.rs:109-118：非法入参在
// 发请求之前就失败。
func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}
	fp := apiutil.Fingerprint{SID: "S", EDT: "E"}
	cases := []struct {
		name string
		q    Query
	}{
		{"空事件", Query{EventID: "", VerifyType: 32, Proof: "1"}},
		{"空白事件", Query{EventID: "   ", VerifyType: 32, Proof: "1"}},
		{"事件过长", Query{EventID: strings.Repeat("x", 4097), VerifyType: 32, Proof: "1"}},
		{"空验证码", Query{EventID: "e", VerifyType: 32, Proof: ""}},
		{"空白验证码", Query{EventID: "e", VerifyType: 32, Proof: "\t\n"}},
		{"验证码过长", Query{EventID: "e", VerifyType: 32, Proof: strings.Repeat("1", 16385)}},
		{"不支持的类型", Query{EventID: "e", VerifyType: 34, Proof: "1"}},
	}
	for _, tc := range cases {
		c := &recordedClient{raw: successRaw(t)}
		_, err := ExecuteWithFingerprint(context.Background(), c, id, tc.q, fp)
		if err == nil {
			t.Fatalf("%s: 期望校验失败", tc.name)
		}
		if err.Kind != apierr.KindInput {
			t.Fatalf("%s: kind=%q，期望 input", tc.name, err.Kind)
		}
		if c.calls != 0 {
			t.Fatalf("%s: 校验失败不应发起请求", tc.name)
		}
	}
}

// TestExecuteTypedNilOnSuccess 守住 typed-nil：成功时返回的 *ApiError 必须是 nil。
func TestExecuteTypedNilOnSuccess(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw(t)}
	got, apiErr := ExecuteWithFingerprint(context.Background(), c, id,
		Query{EventID: "e", VerifyType: 23, Proof: "p"}, apiutil.Fingerprint{SID: "S", EDT: "E"})
	if apiErr != nil || got == nil {
		t.Fatalf("dto=%v err=%v", got, apiErr)
	}
}
