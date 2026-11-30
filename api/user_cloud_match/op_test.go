package user_cloud_match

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

const testHash = "FC4BE23B4E972707F36B8A828A93BA8A"

func TestExecuteAssembly(t *testing.T) {
	oldClock := nowSeconds
	nowSeconds = func() uint64 { return 1700000000 }
	defer func() { nowSeconds = oldClock }()

	id := apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "mid", DFID: "dfid"}
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[[]]}`)}
	result, err := Execute(context.Background(), c, id, Query{Hash: testHash})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil {
		t.Fatal("nil DTO")
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/album_audio/audio" ||
		ep.Router != "kmr.service.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("mode=%+v", c.mode)
	}
	if len(ep.Params) != 0 {
		t.Fatalf("params 应为空: %v", ep.Params)
	}
	if ep.Headers["clienttime"] != "1700000000" {
		t.Fatalf("clienttime header=%q", ep.Headers["clienttime"])
	}

	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["appid"] != float64(3116) || body["clientver"] != float64(11440) {
		t.Fatalf("body=%v", body)
	}
	if body["mid"] != "mid" || body["dfid"] != "dfid" {
		t.Fatalf("body identity=%v", body)
	}
	if body["key"] == "" || body["clienttime"] != float64(1700000000) {
		t.Fatalf("body time/key=%v", body)
	}
	data, _ := body["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("data=%v", body["data"])
	}
	entry, _ := data[0].(map[string]any)
	if entry["hash"] != strings.ToLower(testHash) {
		t.Fatalf("hash 未小写: %v", entry["hash"])
	}
	for _, key := range []string{"show_privilege", "show_author_alias", "show_rel_album_audio_info", "show_remarks"} {
		if body[key] != float64(0) {
			t.Fatalf("%s=%v", key, body[key])
		}
	}
}

func TestExecuteInvalidHashNoRequest(t *testing.T) {
	c := &fakeClient{}
	_, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t"}, Query{Hash: "bad"})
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
	entry, ok := api.Lookup(api.OpUserCloudMatch)
	if !ok {
		t.Fatal("user_cloud_match 未注册")
	}
	if _, err := entry.Handler(context.Background(), &fakeClient{}, apiutil.Identity{UserID: 1, Token: "t"}, Query{}); err == nil {
		t.Fatal("错误 Query 类型应报错")
	}
}
