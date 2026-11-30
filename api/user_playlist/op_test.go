package user_playlist

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	ep  apiutil.Endpoint
	id  apiutil.Identity
	raw []byte
	err error
}

func (c *recordedClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func successRaw(t *testing.T) []byte {
	t.Helper()
	b, _ := json.Marshal(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"info": []any{}, "list_count": 0},
	})
	return b
}

func TestExecuteEndpointAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "secret-token", MID: "mid", DFID: "dfid"}
	c := &recordedClient{raw: successRaw(t)}
	got, err := Execute(context.Background(), c, id, Query{Page: 2, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if got.Page.Total == nil || *got.Page.Total != 0 {
		t.Fatalf("total=%v", got.Page.Total)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v7/get_all_list" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Router != cloudListHost {
		t.Fatalf("Router=%q want %q", ep.Router, cloudListHost)
	}
	if ep.Params["plat"] != "1" || ep.Params["userid"] != "900001" || ep.Params["token"] != "secret-token" {
		t.Fatalf("Params 不符: %+v", ep.Params)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.UserID != 900001 || body.Token != "secret-token" || body.TotalVer != 979 ||
		body.Type != 2 || body.Page != 2 || body.PageSize != 50 {
		t.Fatalf("Body 不符: %+v", body)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
	}{
		{"anonymous", apiutil.Identity{}, Query{Page: 1, PageSize: 10}},
		{"empty-token", apiutil.Identity{UserID: 1}, Query{Page: 1, PageSize: 10}},
		{"page-zero", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 0, PageSize: 10}},
		{"size-zero", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 1, PageSize: 0}},
		{"size-too-large", apiutil.Identity{UserID: 1, Token: "t"}, Query{Page: 1, PageSize: 201}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedClient{raw: successRaw(t)}
			_, err := Execute(context.Background(), c, tc.id, tc.q)
			if err == nil {
				t.Fatal("期望校验失败")
			}
			if c.ep.Path != "" || c.ep.Params != nil {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}

func TestErrorTextNoSecrets(t *testing.T) {
	// 错误文本不得包含 token/签名/URL。
	err := apierr.New(apierr.KindAuthentication, "请先登录")
	if strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "http") {
		t.Fatalf("错误文本泄露凭证: %s", err.Error())
	}
}
