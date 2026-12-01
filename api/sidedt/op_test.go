package sidedt

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"probe/api/verify_user_info"
	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	calls int
	ep    apiutil.Endpoint
	raw   []byte
	err   error
}

func (c *recordedClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.calls++
	c.ep = ep
	return c.raw, c.err
}

// TestExecuteComposesFingerprintAndVerify 钉住 sidedt.rs:6-14 的组合语义：
// 返回的字节是 {"acknowledged":true}，请求里带本轮生成的 sid/edt。
func TestExecuteComposesFingerprintAndVerify(t *testing.T) {
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "mid", DFID: "dfid", RenderFingerprint: "fp"}
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0}`)}
	out, err := Execute(context.Background(), c, id,
		verify_user_info.Query{EventID: "ev", VerifyType: 32, Proof: "123456"})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"acknowledged":true}` {
		t.Fatalf("返回字节=%q", out)
	}
	if c.ep.Origin != apiutil.OriginVerification || c.ep.Path != "/v4/verify_user_info" ||
		c.ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", c.ep)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["eventid"] != "ev" || body["v_type"] != float64(32) || body["code"] != "123456" {
		t.Fatalf("body 不符: %v", body)
	}
	sid, _ := body["sid"].(string)
	rawSID, decodeErr := base64.StdEncoding.DecodeString(sid)
	if decodeErr != nil || len(rawSID) != 256 {
		t.Fatalf("sid 应为 RSA-2048 密文: len=%d err=%v", len(rawSID), decodeErr)
	}
	edt, _ := body["edt"].(string)
	rawEDT, decodeErr := base64.StdEncoding.DecodeString(edt)
	if decodeErr != nil || len(rawEDT) == 0 || len(rawEDT)%16 != 0 {
		t.Fatalf("edt 应为 AES 分组密文: len=%d err=%v", len(rawEDT), decodeErr)
	}
}

// TestExecuteBusinessFailure 失败响应原样透出 business 码，不返回字节。
func TestExecuteBusinessFailure(t *testing.T) {
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "mid", DFID: "dfid"}
	c := &recordedClient{raw: []byte(`{"status":0,"error_code":30791}`)}
	out, err := Execute(context.Background(), c, id,
		verify_user_info.Query{EventID: "ev", VerifyType: 32, Proof: "bad"})
	if err == nil || err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != 30791 {
		t.Fatalf("err=%+v out=%q", err, out)
	}
	if out != nil {
		t.Fatalf("失败时不应返回字节: %q", out)
	}
}

// TestExecuteInvalidInputNoRequest 空验证码在发请求前失败。
func TestExecuteInvalidInputNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 9, Token: "t", MID: "mid", DFID: "dfid"}
	c := &recordedClient{raw: []byte(`{"status":1}`)}
	_, err := Execute(context.Background(), c, id,
		verify_user_info.Query{EventID: "ev", VerifyType: 23, Proof: ""})
	if err == nil || err.Kind != apierr.KindInput {
		t.Fatalf("err=%+v", err)
	}
	if c.calls != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}
