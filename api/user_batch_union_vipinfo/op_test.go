package user_batch_union_vipinfo

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apiutil"
)

type recordingClient struct {
	called int
	ep     apiutil.Endpoint
	id     apiutil.Identity
	raw    []byte
	err    error
}

func (c *recordingClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.called++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

const successRaw = `{"status":1,"error_code":0,"data":{"busi_vip":{"479969254":[{"busi_type":"concept","product_type":"svip","is_vip":1,"is_paid_vip":1,"y_type":0}]}}}`

func TestExecuteEndpointAssembly(t *testing.T) {
	c := &recordingClient{raw: []byte(successRaw)}
	id := apiutil.Identity{UserID: 7, Token: "secret-token", MID: "m", DFID: "d"}
	got, err := Execute(context.Background(), c, id, Query{UserIDs: []uint64{479969254}})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(got) != 1 || got[0].UserID != "479969254" || len(got[0].Products) != 1 {
		t.Fatalf("DTO 不符: %+v", got)
	}
	if c.called != 1 {
		t.Fatalf("应只发一次请求，实际 %d", c.called)
	}
	if c.ep.Origin != apiutil.OriginVip || c.ep.Path != "/v2/batch_union_vipinfo" || c.ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", c.ep)
	}
	if len(c.ep.Params) != 0 {
		t.Fatalf("上游 params 为空，实际 %+v", c.ep.Params)
	}
	if ct := c.ep.Headers["Content-Type"]; ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type 不符: %q", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatalf("body 不是 JSON: %v", err)
	}
	if body["get_type"] != "2" || body["busi_type"] != "concept" || body["clientappid"] != "" {
		t.Fatalf("body 固定字段不符: %+v", body)
	}
	list, ok := body["useridlist"].([]any)
	if !ok || len(list) != 1 || list[0] != float64(479969254) {
		t.Fatalf("useridlist 不符: %+v", body["useridlist"])
	}
	// 错误文本不泄露凭证 / URL。
	if strings.Contains(errToString(err), "token") || strings.Contains(errToString(err), "http") {
		t.Fatal("错误文本泄露凭证或 URL")
	}
}

func TestExecuteRejectsBatchSize(t *testing.T) {
	cases := []struct {
		name string
		ids  []uint64
	}{
		{"empty", nil},
		{"too many", make([]uint64, 21)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordingClient{raw: []byte(successRaw)}
			_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{UserIDs: tc.ids})
			if err == nil {
				t.Fatal("越界批量应报错")
			}
			if c.called != 0 {
				t.Fatal("校验失败不应发请求")
			}
			if strings.Contains(err.Error(), "token") || strings.Contains(err.Error(), "http") {
				t.Fatal("错误文本泄露凭证或 URL")
			}
		})
	}
}

func errToString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
