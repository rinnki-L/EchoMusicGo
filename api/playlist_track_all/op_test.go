package playlist_track_all

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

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
	b, _ := json.Marshal(map[string]any{"status": 1, "error_code": 0, "data": map[string]any{"songs": []any{}}})
	return b
}

func TestExecuteEndpointAssembly(t *testing.T) {
	// 匿名请求（不需登录）。
	id := apiutil.Identity{MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw(t)}
	_, err := Execute(context.Background(), c, id, Query{GlobalID: "gid-1", Page: 3, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/pubsongs/v2/get_other_list_file_nofilt" ||
		ep.Method != http.MethodGet {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	checks := map[string]string{
		"area_code":            "1",
		"begin_idx":            "100", // (3-1)*50
		"plat":                 "1",
		"type":                 "1",
		"mode":                 "1",
		"personal_switch":      "1",
		"extend_fields":        "abtags,hot_cmt,popularization",
		"pagesize":             "50",
		"global_collection_id": "gid-1",
	}
	for k, v := range checks {
		if ep.Params[k] != v {
			t.Errorf("Params[%q]=%q want %q", k, ep.Params[k], v)
		}
	}
	if !strings.HasPrefix(ep.Path, "/pubsongs/") {
		t.Fatal("path 前缀不符")
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{}
	cases := []Query{
		{GlobalID: "g", Page: 0, PageSize: 10},
		{GlobalID: "g", Page: 1, PageSize: 0},
		{GlobalID: "g", Page: 1, PageSize: 201},
		{GlobalID: "", Page: 1, PageSize: 10},
		{GlobalID: strings.Repeat("x", 257), Page: 1, PageSize: 10},
	}
	for _, q := range cases {
		c := &recordedClient{raw: successRaw(t)}
		if _, err := Execute(context.Background(), c, id, q); err == nil {
			t.Fatalf("q=%+v 期望校验失败", q)
		}
		if c.ep.Path != "" {
			t.Fatal("校验失败不应发起请求")
		}
	}
}
