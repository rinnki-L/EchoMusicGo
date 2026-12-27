package song_barrage

import (
	"context"
	"errors"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

const validHash = "0123456789abcdef0123456789abcdef"

type fakeClient struct {
	raw      []byte
	err      error
	endpoint apiutil.Endpoint
	calls    int
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls++
	f.endpoint = ep
	return f.raw, f.err
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls++
	f.endpoint = ep
	return f.raw, f.err
}

func TestExecuteAssemblesSongBarrage(t *testing.T) {
	old := nowSeconds
	nowSeconds = func() uint64 { return 1700000000 }
	defer func() { nowSeconds = old }()
	c := &fakeClient{raw: []byte(`{"status":1,"err_code":0,"childrenid":"154262","current_page":1,"count":2767,"list":[{"id":"c1","user_id":"42","content":"好听"}]}`)}
	page, err := Execute(context.Background(), c, apiutil.Identity{
		UserID: 42, Token: "tok", MID: "mid", UUID: "uuid", DFID: "dfid",
	}, Query{Hash: validHash, Page: 2, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	ep := c.endpoint
	if ep.Method != "GET" || ep.Path != "/index.php" || ep.Router != "m.comment.service.kugou.com" {
		t.Fatalf("endpoint=%+v", ep)
	}
	want := map[string]string{
		"r": "comments/getCommentWithLike", "code": "articulossong", "extdata": validHash,
		"p": "2", "pagesize": "50", "kugouid": "42", "ver": "6", "clienttoken": "tok",
		"appid": "3116", "clientver": "11440", "mid": "mid", "clienttime": "1700000000",
		"key": apiutil.TimestampKey(1700000000), "uuid": "uuid", "dfid": "dfid",
	}
	for k, v := range want {
		if ep.Params[k] != v {
			t.Fatalf("param %s=%q，期望 %q（全部 %v）", k, ep.Params[k], v, ep.Params)
		}
	}
	if page.ResourceID != "154262" || page.Total == nil || *page.Total != 2767 || len(page.Comments) != 1 {
		t.Fatalf("page=%+v", page)
	}
}

func TestExecuteRejectsInvalidQuery(t *testing.T) {
	for _, q := range []Query{
		{Hash: "short", Page: 1, PageSize: 20},
		{Hash: validHash, Page: 0, PageSize: 20},
		{Hash: validHash, Page: 1, PageSize: 0},
	} {
		c := &fakeClient{}
		_, err := Execute(context.Background(), c, apiutil.Identity{}, q)
		if err == nil {
			t.Fatalf("query %+v 应失败", q)
		}
		if e := apierr.Coerce(err); e.Kind != apierr.KindInput {
			t.Fatalf("kind=%v，期望 input", e.Kind)
		}
		if c.calls != 0 {
			t.Fatalf("query %+v 不应发请求", q)
		}
	}
}

func TestExecuteErrors(t *testing.T) {
	if _, err := Execute(context.Background(), &fakeClient{raw: []byte(`{"status":0,"err_code":5}`)}, apiutil.Identity{}, Query{Hash: validHash, Page: 1, PageSize: 20}); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Execute(context.Background(), &fakeClient{raw: []byte("bad")}, apiutil.Identity{}, Query{Hash: validHash, Page: 1, PageSize: 20}); err == nil {
		t.Fatal("解码失败应报错")
	}
	if _, err := Execute(context.Background(), &fakeClient{err: errors.New("boom")}, apiutil.Identity{}, Query{Hash: validHash, Page: 1, PageSize: 20}); err == nil {
		t.Fatal("传输失败应报错")
	}
}

func TestHandlerRegistration(t *testing.T) {
	e, ok := api.Lookup(api.OpSongBarrage)
	if !ok {
		t.Fatal("song_barrage 未注册")
	}
	if _, ok := e.NewQuery().(*Query); !ok {
		t.Fatalf("NewQuery=%T", e.NewQuery())
	}
	c := &fakeClient{raw: []byte(`{"status":1,"err_code":0,"childrenid":"1","list":[]}`)}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{}, &Query{Hash: validHash, Page: 1, PageSize: 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{}, "wrong"); err == nil {
		t.Fatal("查询类型不匹配应失败")
	}
}
