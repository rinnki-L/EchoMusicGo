package song_barrage

import (
	"context"
	"strconv"
	"testing"

	"probe/apiutil"
)

const validHash = "abcdef0123456789abcdef0123456789"

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func identity() apiutil.Identity {
	return apiutil.Identity{UserID: 42, Token: "TOKEN", MID: "mid-1", DFID: "dfid-1", UUID: "uuid-1"}
}

func TestExecuteAssemblesSongBarrageRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"childrenid":"CID","list":[]}`)}
	page, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Page: 2, PageSize: 30})
	if err != nil {
		t.Fatal(err)
	}
	if page.ResourceID != "CID" {
		t.Fatalf("page=%+v", page)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/index.php" ||
		ep.Router != "m.comment.service.kugou.com" || ep.Method != "GET" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Params["code"] != commentCode || ep.Params["r"] != "comments/getCommentWithLike" ||
		ep.Params["extdata"] != validHash || ep.Params["p"] != "2" || ep.Params["pagesize"] != "30" ||
		ep.Params["kugouid"] != "42" || ep.Params["clienttoken"] != "TOKEN" {
		t.Fatalf("params=%v", ep.Params)
	}
	unix, err := strconv.ParseUint(ep.Params["clienttime"], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if ep.Params["key"] != apiutil.TimestampKey(unix) {
		t.Fatalf("key=%q", ep.Params["key"])
	}
}

func TestExecuteRejectsInvalidInputWithoutRequest(t *testing.T) {
	c := &fakeClient{}
	for _, q := range []Query{
		{Hash: "bad", Page: 1, PageSize: 1},
		{Hash: validHash, Page: 0, PageSize: 1},
		{Hash: validHash, Page: 1, PageSize: 0},
	} {
		if _, err := Execute(context.Background(), c, identity(), q); err == nil {
			t.Errorf("%+v 应报输入错误", q)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求")
	}
}

func TestExecutePropagatesBusinessFailure(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":0,"err_code":400}`)}
	if _, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Page: 1, PageSize: 1}); err == nil {
		t.Fatal("业务失败应透传")
	}
}
