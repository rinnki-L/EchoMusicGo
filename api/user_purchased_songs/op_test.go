package user_purchased_songs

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
	raw    []byte
}

func (c *recordingClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.called++
	c.ep = ep
	return c.raw, nil
}

func TestExecuteEndpointAssembly(t *testing.T) {
	c := &recordingClient{raw: []byte(purchaseRaw)}
	id := apiutil.Identity{UserID: 479969254, Token: "secret-token", MID: "m", DFID: "d"}
	if _, err := Execute(context.Background(), c, id, Query{Page: 1, PageSize: 20}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if c.called != 1 || c.ep.Origin != apiutil.OriginGateway ||
		c.ep.Path != "/openapi/copyright/v1/audio/get_goods" || c.ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", c.ep)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["appid"] != float64(3116) || body["clientver"] != "11440" ||
		body["page"] != float64(1) || body["pagesize"] != float64(20) ||
		body["need_audio_info"] != float64(1) || body["area_code"] != "1" || body["deleted"] != float64(0) {
		t.Fatalf("body 固定字段不符: %+v", body)
	}
	if body["token"] != id.Token {
		t.Fatal("body 应带 token（仅断言，不写日志）")
	}
}

func TestExecuteValidation(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "secret-token-value"}
	cases := []struct {
		name   string
		id     apiutil.Identity
		query  Query
		wantNo bool
	}{
		{"anonymous", apiutil.Identity{}, Query{Page: 1, PageSize: 20}, true},
		{"page zero", id, Query{Page: 0, PageSize: 20}, true},
		{"size too small", id, Query{Page: 1, PageSize: 0}, true},
		{"size too big", id, Query{Page: 1, PageSize: 101}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordingClient{raw: []byte(purchaseRaw)}
			_, err := Execute(context.Background(), c, tc.id, tc.query)
			if err == nil {
				t.Fatal("应报错")
			}
			if c.called != 0 {
				t.Fatal("校验失败不应发请求")
			}
			if strings.Contains(err.Error(), "http") || (tc.id.Token != "" && strings.Contains(err.Error(), tc.id.Token)) {
				t.Fatal("错误文本泄露凭证或 URL")
			}
		})
	}
}
