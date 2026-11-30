package playlist_del

import (
	"context"
	"encoding/base64"
	"net/http"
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

// withSeams 固定测试缝：seed=A1b2C3、时间 1700000000。
func withSeams(t *testing.T) (string, func()) {
	t.Helper()
	const seed = "A1b2C3"
	oldEnvelope, oldClock := newEnvelope, nowSeconds
	newEnvelope = func(value any, userID uint64, token string) (*apiutil.PlaylistEnvelope, error) {
		return apiutil.PlaylistEnvelopeWithSeed(value, userID, token, seed)
	}
	nowSeconds = func() uint64 { return 1700000000 }
	return seed, func() { newEnvelope, nowSeconds = oldEnvelope, oldClock }
}

func TestExecuteAssembly(t *testing.T) {
	seed, restore := withSeams(t)
	defer restore()

	id := apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "m", DFID: "d"}
	reply, err := apiutil.PlaylistEnvelopeWithSeed(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"userid": 900001, "info": []any{map[string]any{"listid": 6409645}}},
	}, id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	c := &recordedClient{raw: reply.Body}
	got, err := Execute(context.Background(), c, id, Query{CloudListID: 6409645})
	if err != nil {
		t.Fatal(err)
	}
	if got.CloudListID == nil || *got.CloudListID != 6409645 {
		t.Fatalf("cloud_list_id=%v", got.CloudListID)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/delete_list" ||
		ep.Router != "cloudlist.service.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Params["clienttime"] != "1700000000" || ep.Params["last_time"] != "1700000000" ||
		ep.Params["last_area"] != "gztx" || ep.Params["key"] != "bad0ee207bf429bd91402b77fc8f7a5b" {
		t.Fatalf("Params 不符: %v", ep.Params)
	}
	p := ep.Params["p"]
	if p != strings.ToUpper(p) || len(p) != 256 {
		t.Fatalf("p 应为大写 256 hex: %q", p)
	}
	// 普通请求（非 RequestCloud）：token/userid 由传输层注入，端点不显式带。
	if _, ok := ep.Params["token"]; ok {
		t.Fatalf("端点 params 不应自带 token: %v", ep.Params)
	}

	// body 是 base64 密文（playlist_del.rs:84），可解密回原 JSON。
	cipher, err := base64.StdEncoding.DecodeString(string(ep.Body))
	if err != nil {
		t.Fatalf("body 不是 base64: %v", err)
	}
	checker, err := apiutil.PlaylistEnvelopeWithSeed(buildBody(Query{CloudListID: 6409645}), id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := checker.Decrypt(cipher)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != `{"listid":6409645,"total_ver":0,"type":1}` {
		t.Fatalf("请求 body 解密=%s", plain)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{CloudListID: 1}, apierr.KindAuthentication},
		{"zero-id", apiutil.Identity{UserID: 1, Token: "t"}, Query{}, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedClient{}
			_, err := Execute(context.Background(), c, tc.id, tc.q)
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

func TestExecuteDecryptFailureIsDecode(t *testing.T) {
	_, restore := withSeams(t)
	defer restore()
	c := &recordedClient{raw: []byte(`{"status":0}`)}
	_, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t"}, Query{CloudListID: 1})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("应 decode: %v", err)
	}
}
