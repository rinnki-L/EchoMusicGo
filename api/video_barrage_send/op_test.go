package video_barrage_send

import (
	"context"
	"errors"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

const validHash = "abcdef0123456789abcdef0123456789"

type fakeClient struct {
	responses [][]byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	index := len(f.endpoints) - 1
	if index < len(f.responses) {
		return f.responses[index], nil
	}
	return []byte(`{"status":1,"err_code":0}`), nil
}

func identity() apiutil.Identity {
	return apiutil.Identity{UserID: 42, Token: "TOKEN", MID: "mid-1", DFID: "dfid-1", UUID: "uuid-1"}
}

func videoPage(childrenID string) []byte {
	return []byte(`{"status":1,"childrenid":"` + childrenID + `","list":[]}`)
}

func TestExecuteResolvesThenAddsComment(t *testing.T) {
	c := &fakeClient{responses: [][]byte{
		videoPage("VID"),
		[]byte(`{"status":1,"err_code":0}`),
	}}
	ack, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Name: "MV name", Content: "  hi  "})
	if err != nil {
		t.Fatal(err)
	}
	if !ack.Accepted {
		t.Fatalf("ack=%+v", ack)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	if c.endpoints[0].Params["code"] != videoCode {
		t.Fatalf("解析 code=%q", c.endpoints[0].Params["code"])
	}
	ep := c.endpoints[1]
	if ep.Method != "GET" || ep.Path != "/index.php" || ep.Router != "m.comment.service.kugou.com" {
		t.Fatalf("写入请求=%+v", ep)
	}
	if len(ep.Body) != 0 || len(ep.Headers) != 0 {
		t.Fatalf("MV 写入不应带 body/headers: body=%q headers=%v", ep.Body, ep.Headers)
	}
	want := map[string]string{
		"r": "comments/addcomment", "code": videoCode, "childrenid": "VID",
		"childrenname": "MV name", "ver": "1.02", "content": "hi", "clientver": "11440",
		"mid": "mid-1", "clienttoken": "TOKEN", "kugouid": "42", "appid": "3116",
	}
	for key, value := range want {
		if ep.Params[key] != value {
			t.Errorf("params[%s]=%q，期望 %q", key, ep.Params[key], value)
		}
	}
	for _, absent := range []string{"key", "clienttime", "uuid", "dfid"} {
		if _, ok := ep.Params[absent]; ok {
			t.Errorf("MV 写入不应带 %s: %v", absent, ep.Params)
		}
	}
}

func TestExecuteKeepsEmptyNameVerbatim(t *testing.T) {
	c := &fakeClient{responses: [][]byte{videoPage("VID")}}
	if _, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Content: "hi"}); err != nil {
		t.Fatal(err)
	}
	// 与歌曲弹幕不同：MV 不回落解析出的 resource_name。
	if got, ok := c.endpoints[1].Params["childrenname"]; !ok || got != "" {
		t.Fatalf("childrenname=%q", got)
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeClient{}
	notLogged := identity()
	notLogged.UserID = 0
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"未登录", notLogged, Query{Hash: validHash, Content: "hi"}, apierr.KindAuthentication},
		{"空内容", identity(), Query{Hash: validHash, Content: ""}, apierr.KindInput},
		{"超长", identity(), Query{Hash: validHash, Content: strings.Repeat("弹", 101)}, apierr.KindInput},
		{"坏 hash", identity(), Query{Hash: "bad", Content: "hi"}, apierr.KindInput},
	}
	for _, tc := range cases {
		_, err := Execute(context.Background(), c, tc.id, tc.q)
		var apiErr *apierr.ApiError
		if !errors.As(err, &apiErr) || apiErr.Kind != tc.kind {
			t.Errorf("%s: err=%v，期望 kind=%s", tc.name, err, tc.kind)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求")
	}
}

func TestExecuteRejectsUnresolvedResource(t *testing.T) {
	c := &fakeClient{responses: [][]byte{videoPage("")}}
	_, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Content: "hi"})
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindBusiness {
		t.Fatalf("err=%v", err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("解析失败不应发写入")
	}
}
