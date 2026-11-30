package user_cloud

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func identityFixture() apiutil.Identity {
	return apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "mid", DFID: "dfid", GUID: "guid"}
}

func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}

type recordedClient struct {
	ep   apiutil.Endpoint
	mode apiutil.RequestMode
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.call++
	c.ep, c.mode = ep, mode
	return c.raw, c.err
}

func (c *recordedClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.ep = ep
	return c.raw, c.err
}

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

func encryptedReply(t *testing.T, seed string, id apiutil.Identity, value any) []byte {
	t.Helper()
	env, err := apiutil.PlaylistEnvelopeWithSeed(value, id.UserID, id.Token, seed)
	if err != nil {
		t.Fatal(err)
	}
	return env.Body
}

func TestExecuteAssembly(t *testing.T) {
	seed, restore := withSeams(t)
	defer restore()
	id := identityFixture()
	reply := encryptedReply(t, seed, id, map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{
			"list_count": "1",
			"list": []any{map[string]any{
				"kv_id": 111, "album_audio_id": 38232532, "name": "歌手 - 歌.mp3",
				"hash": "H", "authors": []any{map[string]any{"author_id": 9, "author_name": "歌手"}},
			}},
		},
	})
	c := &recordedClient{raw: reply}
	page, err := Execute(context.Background(), c, id, Query{Page: 1, PageSize: 30})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Page.Items) != 1 || page.Page.Items[0].Song.ID != "38232532" {
		t.Fatalf("page=%+v", page.Page)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginMcloud || ep.Path != "/v1/get_list" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("mode=%+v（应 request_mcloud）", c.mode)
	}
	if ep.Params["appid"] != "3116" || ep.Params["clientver"] != "11440" || ep.Params["mid"] != "mid" {
		t.Fatalf("params=%v", ep.Params)
	}
	p := ep.Params["p"]
	if p != strings.ToUpper(p) || len(p) != 256 {
		t.Fatalf("p 应为大写 256 hex: len=%d", len(p))
	}
	for _, excluded := range []string{"token", "userid", "dfid", "uuid", "signature"} {
		if _, ok := ep.Params[excluded]; ok {
			t.Fatalf("params 不应带 %s: %v", excluded, ep.Params)
		}
	}

	// 请求 body 可解密回原 JSON（map 键排序）。
	checker, _ := apiutil.PlaylistEnvelopeWithSeed(map[string]any{
		"page": 1, "pagesize": 30, "getkmr": 1,
	}, id.UserID, id.Token, seed)
	plain, err := checker.Decrypt(ep.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != `{"getkmr":1,"page":1,"pagesize":30}` {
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
		{"anonymous", apiutil.Identity{}, Query{Page: 1, PageSize: 30}, apierr.KindAuthentication},
		{"zero-page", identityFixture(), Query{Page: 0, PageSize: 30}, apierr.KindInput},
		{"zero-size", identityFixture(), Query{Page: 1, PageSize: 0}, apierr.KindInput},
		{"too-big", identityFixture(), Query{Page: 1, PageSize: 101}, apierr.KindInput},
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
	c := &recordedClient{raw: []byte("not-json")}
	_, err := Execute(context.Background(), c, identityFixture(), Query{Page: 1, PageSize: 30})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("应 decode: %v", err)
	}
}

func TestHandlerTypeMismatch(t *testing.T) {
	entry, ok := api.Lookup(api.OpUserCloud)
	if !ok {
		t.Fatal("user_cloud 未注册")
	}
	if _, err := entry.Handler(context.Background(), &recordedClient{}, identityFixture(), Query{}); err == nil {
		t.Fatal("错误 Query 类型应报错")
	}
}

func TestJSONNumberKeptInExtension(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"list":[{"kv_id":1,"name":"n","foo":1234567890123456789}]}}`)
	page, apiErr := Convert(raw, 1, 30)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	ext := page.Page.Items[0].ProviderExtension.(map[string]any)
	b, _ := json.Marshal(ext)
	if !strings.Contains(string(b), "1234567890123456789") {
		t.Fatalf("扩展大整数丢精度: %s", b)
	}
}
