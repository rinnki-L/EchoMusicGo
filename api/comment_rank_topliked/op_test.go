package comment_rank_topliked

import (
	"context"
	"errors"
	"testing"

	"probe/api"
	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	err       error
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, f.err
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"err_code":0,"data":{"list":[]}}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: "9", Hash: "H", Page: 1, PageSize: 20})
	if err != nil || got == nil {
		t.Fatalf("execute: %v", err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/r/v1/rank/topliked" || ep.Router != "m.comment.service.kugou.com" || ep.Method != "GET" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if ep.Params["schash"] != "H" || ep.Params["extdata"] != "H" || ep.Params["ver"] != "10" || ep.Params["ret_images"] != "1" {
		t.Fatalf("params: %+v", ep.Params)
	}
}

func TestMissingHash(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: "9", Page: 1, PageSize: 20}); err == nil {
		t.Fatal("missing hash should fail")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("should not request")
	}
}

// TestExecuteEmptyAndMissing 覆盖空集合 / 字段缺失 / 分页非法。
func TestExecuteEmptyAndMissing(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"err_code":0,"data":{}}`)}
	p, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: "9", Hash: "H", Page: 1, PageSize: 20})
	if err != nil || p == nil || len(p.Comments) != 0 {
		t.Fatalf("empty page: p=%+v err=%v", p, err)
	}
	for _, q := range []Query{
		{Hash: "H", Page: 1, PageSize: 20},
		{ID: "9", Hash: "H", PageSize: 20},
		{ID: "9", Hash: "H", Page: 1},
	} {
		bad := &fakeClient{}
		if _, err := Execute(context.Background(), bad, apiutil.Identity{}, q); err == nil {
			t.Fatalf("query %+v 应失败", q)
		}
		if len(bad.endpoints) != 0 {
			t.Fatalf("query %+v 不应发起请求", q)
		}
	}
}

// TestExecuteErrors 覆盖业务失败与传输错误。
func TestExecuteErrors(t *testing.T) {
	if _, err := Execute(context.Background(), &fakeClient{raw: []byte(`{"status":0,"err_code":5,"data":null}`)}, apiutil.Identity{}, Query{ID: "9", Hash: "H", Page: 1, PageSize: 20}); err == nil {
		t.Fatal("business failure should fail")
	}
	if _, err := Execute(context.Background(), &fakeClient{raw: []byte("bad")}, apiutil.Identity{}, Query{ID: "9", Hash: "H", Page: 1, PageSize: 20}); err == nil {
		t.Fatal("decode failure should fail")
	}
	if _, err := Execute(context.Background(), &fakeClient{err: errors.New("boom")}, apiutil.Identity{}, Query{ID: "9", Hash: "H", Page: 1, PageSize: 20}); err == nil {
		t.Fatal("transport failure should fail")
	}
}

// TestHandler 覆盖 init() 注册的 Handler 闭包（正常 + 查询类型不匹配）。
func TestHandler(t *testing.T) {
	e, ok := api.Lookup(api.OpCommentRankTopliked)
	if !ok {
		t.Fatal("comment_rank_topliked 未注册")
	}
	if _, ok := e.NewQuery().(*Query); !ok {
		t.Fatalf("NewQuery 返回 %T", e.NewQuery())
	}
	c := &fakeClient{raw: []byte(`{"status":1,"err_code":0,"data":{"list":[]}}`)}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{}, &Query{ID: "9", Hash: "H", Page: 1, PageSize: 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{}, "wrong"); err == nil {
		t.Fatal("错误查询类型应失败")
	}
}
