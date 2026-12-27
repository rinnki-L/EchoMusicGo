package privilege_lite

import (
	"context"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func uint64ptr(v uint64) *uint64 { return &v }

func TestExecuteBuildsBody(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	q := Query{Resources: []ResourceQuery{
		{Hash: "ABCDEF0123456789ABCDEF0123456789", AlbumID: uint64ptr(5)},
		{Hash: "ffffffffffffffffffffffffffffffff"},
	}}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, q); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求数=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/get_res_privilege/lite" ||
		ep.Router != "media.store.kugou.com" {
		t.Fatalf("端点不符: %+v", ep)
	}
	want := `{"appid":3116,"area_code":1,"behavior":"play","clientver":11440,"need_hash_offset":1,"relate":1,"support_verify":1,"resource":[{"type":"audio","page_id":0,"hash":"abcdef0123456789abcdef0123456789","album_id":"5"},{"type":"audio","page_id":0,"hash":"ffffffffffffffffffffffffffffffff","album_id":0}],"qualities":["128","320","flac","high","viper_atmos","viper_tape","viper_clear","super","multitrack"]}`
	if string(ep.Body) != want {
		t.Fatalf("body 不符:\n got=%s\nwant=%s", ep.Body, want)
	}
}

func TestExecuteValidation(t *testing.T) {
	cases := []struct {
		name string
		q    Query
	}{
		{"empty", Query{}},
		{"too-many", func() Query {
			rs := make([]ResourceQuery, 101)
			for i := range rs {
				rs[i] = ResourceQuery{Hash: "0123456789abcdef0123456789abcdef"}
			}
			return Query{Resources: rs}
		}()},
		{"bad-hash", Query{Resources: []ResourceQuery{{Hash: "short"}}}},
		{"non-hex", Query{Resources: []ResourceQuery{{Hash: "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"}}}},
		{"duplicate", Query{Resources: []ResourceQuery{
			{Hash: "0123456789abcdef0123456789abcdef"},
			{Hash: "0123456789ABCDEF0123456789ABCDEF"},
		}}},
	}
	for _, tc := range cases {
		c := &fakeClient{}
		_, err := Execute(context.Background(), c, apiutil.Identity{}, tc.q)
		if err == nil {
			t.Fatalf("%s 应报错", tc.name)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%s 应为 input 错误，得 %T %v", tc.name, err, err)
		}
		if len(c.endpoints) != 0 {
			t.Fatalf("%s 校验失败不应发请求", tc.name)
		}
	}
}

func TestRegisteredHandler(t *testing.T) {
	entry, ok := api.Lookup(api.OpPrivilegeLite)
	if !ok {
		t.Fatal("privilege_lite 未注册")
	}
	q := entry.NewQuery().(*Query)
	q.Resources = []ResourceQuery{{Hash: "0123456789abcdef0123456789abcdef"}}
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[{"hash":"h"}]}`)}
	dto, err := entry.Handler(context.Background(), c, apiutil.Identity{}, q)
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	rs, ok := dto.([]domain.ResourcePrivileges)
	if !ok || len(rs) != 1 {
		t.Fatalf("Handler 返回不符: %#v", dto)
	}
	if _, err := entry.Handler(context.Background(), c, apiutil.Identity{}, "wrong"); err == nil {
		t.Fatal("查询类型不匹配应报错")
	}
}
