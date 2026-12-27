package apiutil

import (
	"net/http"
	"testing"
)

// 自 t6a 起新增的 origin（对齐上游 request.rs:119-130/569/610-633）。
// 复核三件事：host 映射正确；WebGateway 与 Gateway 同 host 但走 web 签名；
// Gateway 既有行为（android 签名）不变。
func TestNewOriginsHostAndSigning(t *testing.T) {
	cases := []struct {
		origin Origin
		host   string
		web    bool
	}{
		{OriginWebGateway, "https://gateway.kugou.com", true},
		{OriginMiniYueku, "https://miniyueku.kugou.com", false},
		{OriginAudioExtend, "https://openapicdn.kugou.com", false},
		{OriginGateway, "https://gateway.kugou.com", false}, // 既有行为不变
	}
	for _, tc := range cases {
		body := []byte(`{"x":1}`)
		req := assembleForTest(t, testIdentity(), Endpoint{
			Origin: tc.origin, Path: "/p", Method: http.MethodPost,
			Params: map[string]string{"k": "v"}, Body: body,
		}, RequestMode{})
		if req.Host != tc.host {
			t.Errorf("%s host=%q，期望 %q", tc.origin, req.Host, tc.host)
		}
		signed := req.Parameters["signature"]
		if signed == "" {
			t.Fatalf("%s 缺少 signature", tc.origin)
		}
		// 去掉 signature 后独立重算，验证选中了正确的签名算法。
		params := make(map[string]string, len(req.Parameters))
		for k, v := range req.Parameters {
			if k != "signature" {
				params[k] = v
			}
		}
		if tc.web {
			if want := SignatureWeb(params, body); signed != want {
				t.Errorf("%s 应使用 web 签名: got=%s want=%s", tc.origin, signed, want)
			}
			if signed == SignatureAndroid(params, body) {
				t.Errorf("%s web 签名不应等于 android 签名", tc.origin)
			}
		} else {
			if want := SignatureAndroid(params, body); signed != want {
				t.Errorf("%s 应使用 android 签名: got=%s want=%s", tc.origin, signed, want)
			}
		}
	}
}

func TestNewOriginsEndpointHostFallback(t *testing.T) {
	// 未知 origin 仍然拒绝（既有行为）。
	if _, ok := endpointHost("bogus", "https://gateway.kugou.com"); ok {
		t.Fatal("未知 origin 不应有 host")
	}
}
