package user_update_avatar

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedModeClient struct {
	ep    apiutil.Endpoint
	mode  apiutil.RequestMode
	raw   []byte
	err   error
	calls int
}

func (c *recordedModeClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.calls++
	c.ep, c.mode = ep, mode
	return c.raw, c.err
}

func TestExecuteSubmitsPhotoPatch(t *testing.T) {
	id := apiutil.Identity{MID: "mid-1", DFID: "d", UserID: 900001, Token: "fixture-token"}
	c := &recordedModeClient{raw: []byte(`{"status":1,"error_code":34236}`)}
	update, apiErr := Execute(context.Background(), c, id, Query{FileName: "avatar_1.jpg"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if !update.ReviewPending {
		t.Fatal("应透传待审核标记")
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/update_userinfo" ||
		ep.Router != "update.user.kugou.com" || ep.Method != http.MethodPost || len(ep.Params) != 0 {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("传输模式应为 request_grade: %+v", c.mode)
	}

	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || len(data) != 1 {
		t.Fatalf("data 应只有 photo: %v", body["data"])
	}
	if data["photo"] != "avatar_1.jpg" {
		t.Fatalf("photo=%v", data["photo"])
	}
	// key 与同一请求体里的秒级 clienttime 对齐。
	clienttime, ok := body["clienttime"].(float64)
	if !ok {
		t.Fatalf("clienttime=%v", body["clienttime"])
	}
	if body["key"] != apiutil.TimestampKey(uint64(clienttime)) {
		t.Fatalf("key 应等于 timestamp_key(clienttime): %v", body["key"])
	}
	if strings.Contains(string(ep.Body), "fixture-token") {
		t.Fatal("请求体不应包含明文 token")
	}
}

func TestExecuteRejectsInvalidFileReferences(t *testing.T) {
	c := &recordedModeClient{raw: []byte(`{"status":1,"error_code":0}`)}
	id := apiutil.Identity{MID: "m", DFID: "d", UserID: 1, Token: "t"}
	for _, name := range []string{
		"",
		strings.Repeat("a", 257),
		"../avatar.jpg",
		"avatar.jpg?x=1",
		"avatar 1.jpg",
		"头像.jpg",
		"avatar/1.jpg",
	} {
		_, apiErr := Execute(context.Background(), c, id, Query{FileName: name})
		if apiErr == nil || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%q 应 input 错误: %v", name, apiErr)
		}
	}
	if c.calls != 0 {
		t.Fatal("校验失败不应发起请求")
	}

	// 合法字符集：字母数字与 _ . -。
	for _, name := range []string{"a", "avatar_1.PNG", "a-b.c_d", strings.Repeat("a", 256)} {
		calls := c.calls
		if _, apiErr := Execute(context.Background(), c, id, Query{FileName: name}); apiErr != nil {
			t.Fatalf("%q 应允许: %v", name, apiErr)
		}
		if c.calls != calls+1 {
			t.Fatalf("%q 未发起请求", name)
		}
	}
}

func TestExecuteRequiresAccount(t *testing.T) {
	c := &recordedModeClient{raw: []byte(`{"status":1,"error_code":0}`)}
	_, apiErr := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, Query{FileName: "a.png"})
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("未登录应 authentication: %v", apiErr)
	}
	if c.calls != 0 {
		t.Fatal("未登录不应发起请求")
	}
}

func TestExecutePropagatesSubmitFailure(t *testing.T) {
	c := &recordedModeClient{raw: []byte(`{"status":0,"error_code":20018}`)}
	id := apiutil.Identity{MID: "m", DFID: "d", UserID: 1, Token: "t"}
	_, apiErr := Execute(context.Background(), c, id, Query{FileName: "a.png"})
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication ||
		apiErr.Code == nil || *apiErr.Code != 20018 {
		t.Fatalf("应透传 20018: %v", apiErr)
	}
	if strings.Contains(apiErr.Error(), "http") {
		t.Fatalf("错误文本不应含 URL: %q", apiErr.Error())
	}
}
