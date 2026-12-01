package login_device_kick

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	ep   apiutil.Endpoint
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.ep = ep
	return c.raw, c.err
}

func validQuery() Query {
	return Query{
		TargetMID:            "target-mid",
		ActiveAtSeconds:      1760500000,
		AppID:                1005,
		ClientVersion:        11440,
		TransportFingerprint: "target-fp",
	}
}

func TestExecuteAssemblesDeviceLogoutRequest(t *testing.T) {
	old := nowMilliseconds
	nowMilliseconds = func() uint64 { return 1700000000123 }
	defer func() { nowMilliseconds = old }()

	id := apiutil.Identity{MID: "self-mid", DFID: "dfid", UserID: 900001, Token: "fixture-token"}
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0}`)}
	ack, err := Execute(context.Background(), c, id, validQuery())
	if err != nil {
		t.Fatal(err)
	}
	if !ack.Removed {
		t.Fatal("成功应返回 removed=true")
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginDeviceLogout || ep.Path != "/loginservice/v1/dev_logout" ||
		ep.Router != "" || ep.Method != http.MethodGet || len(ep.Body) != 0 {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	want := map[string]string{
		"srcappid":    "2919",
		"plat":        "1",
		"t_mid":       "target-mid",
		"t":           "1760500000",
		"t_appid":     "1005",
		"t_clientver": "11440",
		"dfid":        "target-fp",
		"uuid":        "-",
		"clienttime":  "1700000000123",
	}
	for key, value := range want {
		if ep.Params[key] != value {
			t.Errorf("param %s=%q, want %q", key, ep.Params[key], value)
		}
	}
	token := ep.Params["token"]
	if !strings.HasPrefix(token, "h5") {
		t.Fatalf("token 前缀不符: %q", token)
	}
	portrait := strings.TrimPrefix(token, "h5")
	if len(portrait) != 256 || strings.ToUpper(portrait) != portrait {
		t.Fatalf("portrait 应为 128 字节大写 hex: len=%d", len(portrait))
	}
	if strings.Contains(strings.ToLower(token), "fixture-token") {
		t.Fatal("token 参数不应包含明文凭证")
	}
}

// Endpoint 交给 apiutil 装配后，Origin=DeviceLogout 必须走 Web 签名，
// 且 h5 token / dfid / uuid 覆盖默认参数、userid 仍由身份注入。
func TestAssembledRequestUsesWebSignature(t *testing.T) {
	old := nowMilliseconds
	nowMilliseconds = func() uint64 { return 1700000000123 }
	defer func() { nowMilliseconds = old }()

	id := apiutil.Identity{MID: "self-mid", DFID: "dfid", UserID: 900001, Token: "fixture-token"}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginDeviceLogout,
		Path:   "/loginservice/v1/dev_logout",
		Method: http.MethodGet,
		Params: map[string]string{
			"token": "h5abc", "clienttime": "1700000000123", "srcappid": "2919",
			"plat": "1", "t_mid": "target-mid", "t": "1760500000",
			"t_appid": "1005", "t_clientver": "11440", "dfid": "target-fp", "uuid": "-",
		},
	}
	client, err := apiutil.NewClient()
	if err != nil {
		t.Fatal(err)
	}
	req, apiErr := client.AssembleRequest(id, ep)
	if apiErr != nil {
		t.Fatalf("装配失败: %v", apiErr)
	}
	params := req.Parameters
	paramsWithoutSignature := make(map[string]string, len(params))
	for key, value := range params {
		if key == "signature" {
			continue
		}
		paramsWithoutSignature[key] = value
	}
	wantSignature := apiutil.SignatureWeb(paramsWithoutSignature, nil)
	if params["signature"] != wantSignature {
		t.Fatalf("signature 应为 Web 签名: %q != %q", params["signature"], wantSignature)
	}
	if params["token"] != "h5abc" || params["dfid"] != "target-fp" || params["uuid"] != "-" {
		t.Fatalf("端点参数应覆盖默认值: %v", params)
	}
	if params["userid"] != "900001" || params["mid"] != "self-mid" {
		t.Fatalf("账号/设备身份应由传输层注入: %v", params)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0}`)}
	id := apiutil.Identity{MID: "self-mid", DFID: "d", UserID: 1, Token: "t"}
	cases := []struct {
		name  string
		id    apiutil.Identity
		query Query
		kind  string
	}{
		{"anonymous", apiutil.Identity{MID: "self-mid", DFID: "d"}, validQuery(), apierr.KindAuthentication},
		{"empty-target", id, func() Query { q := validQuery(); q.TargetMID = ""; return q }(), apierr.KindInput},
		{"self-target", id, func() Query { q := validQuery(); q.TargetMID = "self-mid"; return q }(), apierr.KindInput},
		{"zero-time", id, func() Query { q := validQuery(); q.ActiveAtSeconds = 0; return q }(), apierr.KindInput},
		{"zero-appid", id, func() Query { q := validQuery(); q.AppID = 0; return q }(), apierr.KindInput},
		{"zero-clientver", id, func() Query { q := validQuery(); q.ClientVersion = 0; return q }(), apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Execute(context.Background(), c, tc.id, tc.query)
			if err == nil {
				t.Fatal("期望校验失败")
			}
			if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != tc.kind {
				t.Fatalf("kind 不符: %v", err)
			}
			if c.call != 0 {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}

func TestExecuteEmptyFingerprintFallsBackToDash(t *testing.T) {
	old := nowMilliseconds
	nowMilliseconds = func() uint64 { return 1 }
	defer func() { nowMilliseconds = old }()

	id := apiutil.Identity{MID: "self-mid", DFID: "d", UserID: 1, Token: "t"}
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0}`)}
	q := validQuery()
	q.TransportFingerprint = ""
	if _, err := Execute(context.Background(), c, id, q); err != nil {
		t.Fatal(err)
	}
	if c.ep.Params["dfid"] != "-" {
		t.Fatalf("空指纹应回退 '-': %q", c.ep.Params["dfid"])
	}
}

func TestExecuteErrorTextHasNoCredentials(t *testing.T) {
	id := apiutil.Identity{MID: "self-mid", DFID: "d", UserID: 1, Token: "fixture-token"}
	c := &recordedClient{err: apierr.New(apierr.KindTransport, "网络请求失败")}
	_, err := Execute(context.Background(), c, id, validQuery())
	if err == nil {
		t.Fatal("期望错误")
	}
	if strings.Contains(err.Error(), "fixture-token") || strings.Contains(err.Error(), "http") {
		t.Fatalf("错误文本不应含凭证/URL: %q", err.Error())
	}
}
