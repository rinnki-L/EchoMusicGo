package user_cloud_del

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	ep   apiutil.Endpoint
	mode apiutil.RequestMode
	raw  []byte
	err  error
	call int
}

func (c *fakeClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.call++
	c.ep, c.mode = ep, mode
	return c.raw, c.err
}

func (c *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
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

func idFixture() apiutil.Identity {
	return apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "mid", DFID: "dfid"}
}

func TestExecuteAssembly(t *testing.T) {
	seed, restore := withSeams(t)
	defer restore()
	id := idFixture()
	reply, _ := apiutil.PlaylistEnvelopeWithSeed(map[string]any{
		"status": 1, "error_code": 0, "data": map[string]any{"list_count": "2"},
	}, id.UserID, id.Token, seed)

	aa := uint64(0)
	c := &fakeClient{raw: reply.Body}
	result, err := Execute(context.Background(), c, id, Query{Files: []FileTarget{{KVid: 111, AlbumAudioID: &aa}}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Counters.ListCount == nil || *result.Counters.ListCount != 2 {
		t.Fatalf("counters=%+v", result.Counters)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginMcloud || ep.Path != "/v1/del_files" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("mode=%+v", c.mode)
	}
	for _, excluded := range []string{"token", "userid", "signature"} {
		if _, ok := ep.Params[excluded]; ok {
			t.Fatalf("params 不应带 %s: %v", excluded, ep.Params)
		}
	}

	checker, _ := apiutil.PlaylistEnvelopeWithSeed(map[string]any{
		"data": []any{map[string]any{"kv_id": uint64(111), "album_audio_id": uint64(0)}},
	}, id.UserID, id.Token, seed)
	plain, err := checker.Decrypt(ep.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != `{"data":[{"album_audio_id":0,"kv_id":111}]}` {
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
		{"anonymous", apiutil.Identity{}, Query{Files: []FileTarget{{KVid: 1}}}, apierr.KindAuthentication},
		{"empty", idFixture(), Query{}, apierr.KindInput},
		{"zero-id", idFixture(), Query{Files: []FileTarget{{KVid: 0}}}, apierr.KindInput},
	}
	// 超过 200 条。
	tooMany := make([]FileTarget, 201)
	for i := range tooMany {
		tooMany[i] = FileTarget{KVid: uint64(i + 1)}
	}
	cases = append(cases, struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{"too-many", idFixture(), Query{Files: tooMany}, apierr.KindInput})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &fakeClient{}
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

func TestExecuteDecryptFailureNonJSONIsDecode(t *testing.T) {
	_, restore := withSeams(t)
	defer restore()
	c := &fakeClient{raw: []byte("not json")}
	_, err := Execute(context.Background(), c, idFixture(), Query{Files: []FileTarget{{KVid: 1}}})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("应 decode: %v", err)
	}
}

func TestExecutePlaintextProtocolErrorFallback(t *testing.T) {
	_, restore := withSeams(t)
	defer restore()
	// 明文协议错误体（未加密）：解密失败但仍是合法 JSON → 按明文处理 → business。
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":20001,"msg":"x"}`)}
	_, err := Execute(context.Background(), c, idFixture(), Query{Files: []FileTarget{{KVid: 1}}})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("应 business: %v", err)
	}
	if strings.Contains(err.Error(), "token") {
		t.Fatalf("错误文本泄露 token: %v", err)
	}
}

func TestHandlerTypeMismatch(t *testing.T) {
	entry, ok := api.Lookup(api.OpUserCloudDel)
	if !ok {
		t.Fatal("user_cloud_del 未注册")
	}
	if _, err := entry.Handler(context.Background(), &fakeClient{}, idFixture(), Query{}); err == nil {
		t.Fatal("错误 Query 类型应报错")
	}
}
