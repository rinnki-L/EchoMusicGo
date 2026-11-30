package video_barrage

import (
	"context"
	"strconv"
	"testing"

	"probe/apiutil"
)

const validHash = "abcdef0123456789abcdef0123456789"
const videoCodeLiteral = "db3664c219a6e350b00ab08d7f723a79"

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

func TestExecuteUsesVideoCode(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"childrenid":"VID","list":[]}`)}
	page, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if page.ResourceID != "VID" {
		t.Fatalf("page=%+v", page)
	}
	ep := c.endpoints[0]
	if ep.Params["code"] != videoCodeLiteral {
		t.Fatalf("code=%q", ep.Params["code"])
	}
	if ep.Method != "GET" || ep.Router != "m.comment.service.kugou.com" {
		t.Fatalf("endpoint=%+v", ep)
	}
	unix, err := strconv.ParseUint(ep.Params["clienttime"], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if ep.Params["key"] != apiutil.TimestampKey(unix) {
		t.Fatalf("key=%q", ep.Params["key"])
	}
}

func TestExecuteRejectsInvalidInput(t *testing.T) {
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
