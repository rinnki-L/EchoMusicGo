package login_device

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

var hexPattern = regexp.MustCompile(`^[0-9a-f]+$`)

func TestExecuteAssemblesLoginEnvelopeRequest(t *testing.T) {
	old := nowMilliseconds
	nowMilliseconds = func() uint64 { return 1700000000000 }
	defer func() { nowMilliseconds = old }()

	id := apiutil.Identity{MID: "mid-1", DFID: "dfid-1", UserID: 900001, Token: "fixture-token"}
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0,"data":{"li":[{"mid":"mid-1","t":10},{"mid":"mid-2","t":20}]}}`)}
	devices, err := Execute(context.Background(), c, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 || devices[0].ID != "mid-1" || !devices[0].Current {
		t.Fatalf("当前设备应按 identity.MID 标记: %+v", devices)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/get_dev" ||
		ep.Router != "userinfoservice.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	// 上游 request(...) 传空 params：身份在加密体里，query 只有默认签名参数。
	if len(ep.Params) != 0 {
		t.Fatalf("params 应为空: %v", ep.Params)
	}

	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 5 {
		t.Fatalf("body 键不符: %v", body)
	}
	if body["plat"] != float64(1) || body["userid"] != float64(900001) ||
		body["clienttime_ms"] != float64(1700000000000) {
		t.Fatalf("body 明文部分不符: %v", body)
	}
	pk, _ := body["pk"].(string)
	params, _ := body["params"].(string)
	if len(pk) != 256 || strings.ToUpper(pk) != pk || !hexPattern.MatchString(strings.ToLower(pk)) {
		t.Fatalf("pk 应为 128 字节大写 hex: len=%d", len(pk))
	}
	if params == "" || len(params)%2 != 0 || !hexPattern.MatchString(params) {
		t.Fatalf("params 应为 AES 密文 hex: %q", params)
	}
	// 明文 token 不得出现在请求体里（信封只带 seed 加密后的 params/pk）。
	if strings.Contains(string(ep.Body), "fixture-token") {
		t.Fatal("请求体不应包含明文 token")
	}
}

func TestExecuteRequiresAccount(t *testing.T) {
	c := &recordedClient{}
	for _, id := range []apiutil.Identity{
		{MID: "m", DFID: "d"},
		{MID: "m", DFID: "d", Token: "t"},
	} {
		_, err := Execute(context.Background(), c, id)
		if err == nil {
			t.Fatal("未登录应报错")
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindAuthentication {
			t.Fatalf("应 authentication: %v", err)
		}
	}
	if c.call != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}

func TestExecutePropagatesDecodeFailure(t *testing.T) {
	id := apiutil.Identity{MID: "m", DFID: "d", UserID: 1, Token: "t"}
	c := &recordedClient{raw: []byte(`not-json`)}
	_, err := Execute(context.Background(), c, id)
	if err == nil {
		t.Fatal("坏响应应报错")
	}
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("应 decode: %v", err)
	}
	if strings.Contains(err.Error(), "http") || strings.Contains(err.Error(), id.Token) {
		t.Fatalf("错误文本不应含 URL/token: %q", err.Error())
	}
}

func TestExecuteTransportErrorPreserved(t *testing.T) {
	id := apiutil.Identity{MID: "m", DFID: "d", UserID: 1, Token: "t"}
	want := apierr.New(apierr.KindTransport, "网络请求失败")
	c := &recordedClient{err: want}
	_, err := Execute(context.Background(), c, id)
	if err != want {
		t.Fatalf("传输错误应原样返回: %v", err)
	}
}

func TestExecuteGenericTransportErrorBecomesTransportKind(t *testing.T) {
	id := apiutil.Identity{MID: "m", DFID: "d", UserID: 1, Token: "t"}
	c := &recordedClient{err: errors.New("boom")}
	_, err := Execute(context.Background(), c, id)
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindTransport {
		t.Fatalf("非 ApiError 的传输错误应按 transport 归类: %v", err)
	}
}
