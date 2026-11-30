package user_preference

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	mode apiutil.RequestMode
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpointMode(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.call++
	c.id, c.ep, c.mode = id, ep, mode
	return c.raw, c.err
}

func successRaw() []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"mode":"song","lang":"{\"1\":0.5}"}}`)
}

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "mid", DFID: "dfid", UUID: "uuid-1"}
	c := &recordedClient{raw: successRaw()}
	got, err := Execute(context.Background(), c, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.RecommendationMode == nil || *got.RecommendationMode != "song" {
		t.Fatalf("mode=%v", got.RecommendationMode)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/userpreferservice/v1/get_user_conf" ||
		ep.Method != http.MethodPost || ep.Router != "" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	// request_grade = cloud + clear_defaults：签名由端点自己写进 params。
	if !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("mode=%+v", c.mode)
	}
	for key, want := range map[string]string{
		"appid": "3116", "clientver": "11440", "mid": "mid", "dfid": "dfid", "uuid": "uuid-1",
	} {
		if ep.Params[key] != want {
			t.Fatalf("params[%q]=%q want %q", key, ep.Params[key], want)
		}
	}
	if ep.Params["clienttime"] == "" {
		t.Fatalf("缺 clienttime: %v", ep.Params)
	}
	// 签名可用同一算法对 params（去掉 signature）与 body 复算。
	unsigned := map[string]string{}
	for key, value := range ep.Params {
		if key != "signature" {
			unsigned[key] = value
		}
	}
	if want := apiutil.SignatureAndroid(unsigned, ep.Body); ep.Params["signature"] != want {
		t.Fatalf("signature=%q want %q", ep.Params["signature"], want)
	}
	for key, want := range map[string]string{
		"Content-Type": "application/json", "KG-Rec": "1", "KG-RC": "1",
		"User-Agent": "Android15-1070-11440-201-0-get_user_conf-wifi",
	} {
		if ep.Headers[key] != want {
			t.Fatalf("header[%q]=%q want %q", key, ep.Headers[key], want)
		}
	}

	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["plat"] != float64(1) || body["userid"] != float64(900001) {
		t.Fatalf("body=%v", body)
	}
	if _, ok := body["data"]; ok {
		t.Fatalf("读取请求不应带 data: %v", body)
	}
	portrait, _ := body["p"].(string)
	if len(portrait) != 256 || portrait != strings.ToLower(portrait) {
		t.Fatalf("p 应为小写 256 hex: len=%d", len(portrait))
	}
	if _, err := hex.DecodeString(portrait); err != nil {
		t.Fatalf("p 不是 hex: %v", err)
	}
	encrypted, _ := body["params"].(string)
	if encrypted == "" {
		t.Fatalf("缺 params: %v", body)
	}
	if _, err := hex.DecodeString(encrypted); err != nil {
		t.Fatalf("params 不是 hex: %v", err)
	}
	// token 只应出现在加密材料里，不能明文出现在 body。
	if strings.Contains(string(ep.Body), id.Token) {
		t.Fatal("body 泄露明文 token")
	}
}

func TestExecuteRequiresAccount(t *testing.T) {
	c := &recordedClient{raw: successRaw()}
	_, err := Execute(context.Background(), c, apiutil.Identity{Token: "t"})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindAuthentication {
		t.Fatalf("应 authentication: %v", err)
	}
	if c.call != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}
