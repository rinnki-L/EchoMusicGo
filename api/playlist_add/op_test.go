package playlist_add

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func successRaw() []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"info":{"listid":6409645}}}`)
}

func decodeBody(t *testing.T, ep apiutil.Endpoint) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func num(t *testing.T, body map[string]any, key string) float64 {
	t.Helper()
	v, ok := body[key].(float64)
	if !ok {
		t.Fatalf("body[%q] 不是数字: %#v", key, body[key])
	}
	return v
}

func TestExecuteCreateAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "m", DFID: "d"}
	c := &recordedClient{raw: successRaw()}
	got, err := Execute(context.Background(), c, id, Query{Title: "我的歌单", Private: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.CloudListID == nil || *got.CloudListID != 6409645 {
		t.Fatalf("cloud_list_id=%v", got.CloudListID)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/cloudlist.service/v5/add_list" ||
		ep.Method != http.MethodPost || ep.Router != "" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	// 创建路径用 write_params（playlist_add.rs:84）。
	if ep.Params["last_area"] != "gztx" || ep.Params["userid"] != "900001" ||
		ep.Params["token"] != "fixture-token" || ep.Params["last_time"] == "" {
		t.Fatalf("Params 不符: %v", ep.Params)
	}
	body := decodeBody(t, ep)
	if body["name"] != "我的歌单" || body["token"] != "fixture-token" {
		t.Fatalf("body=%v", body)
	}
	if num(t, body, "userid") != 900001 || num(t, body, "type") != 0 ||
		num(t, body, "source") != 1 || num(t, body, "is_pri") != 1 ||
		num(t, body, "total_ver") != 0 || num(t, body, "from_shupinmv") != 0 {
		t.Fatalf("body=%v", body)
	}
	if body["list_create_gid"] != "" {
		t.Fatalf("list_create_gid=%v", body["list_create_gid"])
	}
	for _, key := range []string{"list_create_listid", "list_create_userid"} {
		if _, ok := body[key]; ok {
			t.Fatalf("创建路径不应有 %s: %v", key, body)
		}
	}
}

func TestExecuteCollectionAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token"}
	creator := uint64(0)
	c := &recordedClient{raw: successRaw()}
	_, err := Execute(context.Background(), c, id, Query{
		Title:   "收藏的歌单",
		Private: true, // 收藏时被强制为 0
		Collection: &Collection{
			Source:          2,
			CreatorID:       &creator, // Some(0) 也要原样写出
			CreatorListID:   11,
			CreatorGlobalID: "gid-11",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	// 收藏路径 params 为空（playlist_add.rs:82）。
	if len(ep.Params) != 0 {
		t.Fatalf("收藏路径 params 应为空: %v", ep.Params)
	}
	body := decodeBody(t, ep)
	if num(t, body, "type") != 1 || num(t, body, "source") != 2 || num(t, body, "is_pri") != 0 {
		t.Fatalf("body=%v", body)
	}
	if num(t, body, "list_create_listid") != 11 || num(t, body, "list_create_userid") != 0 {
		t.Fatalf("body=%v", body)
	}
	if body["list_create_gid"] != "gid-11" {
		t.Fatalf("list_create_gid=%v", body["list_create_gid"])
	}
}

func TestExecuteCollectionWithoutCreatorID(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	c := &recordedClient{raw: successRaw()}
	_, err := Execute(context.Background(), c, id, Query{
		Title:      "收藏",
		Collection: &Collection{Source: 1, CreatorListID: 2, CreatorGlobalID: "g"},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := decodeBody(t, c.ep)
	if _, ok := body["list_create_userid"]; ok {
		t.Fatalf("creator_id=None 不应写 list_create_userid: %v", body)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{Title: "x"}, apierr.KindAuthentication},
		{"blank-title", id, Query{Title: "   "}, apierr.KindInput},
		{"long-title", id, Query{Title: string(make([]byte, 1025))}, apierr.KindInput},
		{"zero-collection-id", id, Query{Title: "x", Collection: &Collection{Source: 1}}, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedClient{raw: successRaw()}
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
