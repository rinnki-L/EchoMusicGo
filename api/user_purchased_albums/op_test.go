package user_purchased_albums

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
	c := &recordingClient{raw: []byte(albumsRaw)}
	id := apiutil.Identity{UserID: 42, Token: "secret-token", MID: "m", DFID: "d"}
	if _, err := Execute(context.Background(), c, id, Query{Page: 2, PageSize: 30}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if c.called != 1 || c.ep.Origin != apiutil.OriginGateway ||
		c.ep.Path != "/openapi/v1/copyright/get_album_goods" || c.ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", c.ep)
	}
	var body map[string]any
	if err := json.Unmarshal(c.ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["appid"] != float64(3116) || body["clientver"] != "11440" ||
		body["page"] != float64(2) || body["pagesize"] != float64(30) || body["deleted"] != float64(0) {
		t.Fatalf("body 固定字段不符: %+v", body)
	}
	if _, ok := body["need_audio_info"]; ok {
		t.Fatal("专辑请求不带 need_audio_info")
	}
}

func TestExecuteValidation(t *testing.T) {
	cases := []struct {
		name  string
		id    apiutil.Identity
		query Query
	}{
		{"anonymous", apiutil.Identity{}, Query{Page: 1, PageSize: 10}},
		{"page zero", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 0, PageSize: 10}},
		{"size zero", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 1, PageSize: 0}},
		{"size too big", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 1, PageSize: 101}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordingClient{raw: []byte(albumsRaw)}
			_, err := Execute(context.Background(), c, tc.id, tc.query)
			if err == nil {
				t.Fatal("应报错")
			}
			if c.called != 0 {
				t.Fatal("校验失败不应发请求")
			}
			if strings.Contains(err.Error(), "http") {
				t.Fatal("错误文本泄露 URL")
			}
		})
	}
}
