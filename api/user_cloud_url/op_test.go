package user_cloud_url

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
	raw  []byte
	err  error
	call int
}

func (c *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.ep = ep
	return c.raw, c.err
}

const testHash = "FC4BE23B4E972707F36B8A828A93BA8A"

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "mid", DFID: "dfid"}
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"url":"http://cdn/x.mp3","backup_url":["b"],"fileSize":42,"extName":"mp3","hash":"lowhash"}}`)}
	src, err := Execute(context.Background(), c, id, Query{Hash: testHash, AlbumAudioID: 38232532, AudioID: 978806, Name: "歌.mp3"})
	if err != nil {
		t.Fatal(err)
	}
	if len(src.URLs) != 1 || src.URLs[0] != "http://cdn/x.mp3" {
		t.Fatalf("urls=%v", src.URLs)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/bsstrackercdngz/v2/query_musicclound_url" || ep.Method != http.MethodGet {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	lower := strings.ToLower(testHash)
	want := map[string]string{
		"hash":           lower,
		"ssa_flag":       "is_fromtrack",
		"version":        "20102",
		"ssl":            "0",
		"album_audio_id": "38232532",
		"pid":            "20026",
		"audio_id":       "978806",
		"kv_id":          "2",
		"key":            apiutil.CloudKey(lower),
		"bucket":         "musicclound",
		"name":           "歌.mp3",
		"with_res_tag":   "0",
	}
	for key, wantValue := range want {
		if ep.Params[key] != wantValue {
			t.Fatalf("params[%q]=%q want %q", key, ep.Params[key], wantValue)
		}
	}
	// 端点 params 不自带凭证（由传输层注入）。
	for _, excluded := range []string{"token", "userid", "signature"} {
		if _, ok := ep.Params[excluded]; ok {
			t.Fatalf("端点 params 不应自带 %s: %v", excluded, ep.Params)
		}
	}
}

func TestExecuteInvalidHashNoRequest(t *testing.T) {
	c := &fakeClient{}
	_, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t"}, Query{Hash: "short"})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("应 input: %v", err)
	}
	if c.call != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}

func TestExecuteAnonymous(t *testing.T) {
	c := &fakeClient{}
	_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Hash: testHash})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindAuthentication {
		t.Fatalf("应 authentication: %v", err)
	}
	if c.call != 0 {
		t.Fatal("匿名不应发起请求")
	}
}

func TestHandlerTypeMismatch(t *testing.T) {
	entry, ok := api.Lookup(api.OpUserCloudURL)
	if !ok {
		t.Fatal("user_cloud_url 未注册")
	}
	if _, err := entry.Handler(context.Background(), &fakeClient{}, apiutil.Identity{UserID: 1, Token: "t"}, Query{}); err == nil {
		t.Fatal("错误 Query 类型应报错")
	}
}
