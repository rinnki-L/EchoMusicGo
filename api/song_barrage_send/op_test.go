package song_barrage_send

import (
	"context"
	"crypto/md5"
	"encoding/hex"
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

func commentPage(childrenID string, withName bool) []byte {
	if withName {
		return []byte(`{"status":1,"childrenid":"` + childrenID + `","list":[{"special_child_name":"Song","content":"x"}]}`)
	}
	return []byte(`{"status":1,"childrenid":"` + childrenID + `","list":[]}`)
}

func TestExecuteResolvesResourceThenSubmits(t *testing.T) {
	c := &fakeClient{responses: [][]byte{
		commentPage("CID", true),
		[]byte(`{"status":1,"err_code":0}`),
	}}
	ack, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Content: "  hello  "})
	if err != nil {
		t.Fatal(err)
	}
	if !ack.Accepted {
		t.Fatalf("ack=%+v", ack)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	first := c.endpoints[0]
	if first.Method != "GET" || first.Params["code"] != commentCode || first.Params["p"] != "1" || first.Params["pagesize"] != "1" {
		t.Fatalf("解析请求=%+v", first)
	}
	second := c.endpoints[1]
	if second.Method != "POST" || second.Params["r"] != "commentsv3/add" ||
		second.Params["childrenid"] != "CID" || second.Params["childrenname"] != "Song" {
		t.Fatalf("提交请求=%+v", second)
	}
	wantBody := `{"data":{"content":"hello","images":[]}}`
	if string(second.Body) != wantBody {
		t.Fatalf("body=%q，期望 %q", second.Body, wantBody)
	}
	wantProof := md5.Sum([]byte("3116LnT6xpN3khm36zse0QzvmgTZ3waWdRSA11440" + second.Params["clienttime"] + "mid-1" + wantBody))
	if second.Params["key"] != hex.EncodeToString(wantProof[:]) {
		t.Fatalf("key=%q", second.Params["key"])
	}
}

func TestExecuteUsesProvidedName(t *testing.T) {
	c := &fakeClient{responses: [][]byte{
		commentPage("CID", true),
		[]byte(`{"status":1,"err_code":0}`),
	}}
	if _, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Name: "MySong", Content: "hi"}); err != nil {
		t.Fatal(err)
	}
	if got := c.endpoints[1].Params["childrenname"]; got != "MySong" {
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
		{"空内容", identity(), Query{Hash: validHash, Content: "   "}, apierr.KindInput},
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
		t.Fatalf("校验失败不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestExecuteAcceptsHundredRunes(t *testing.T) {
	c := &fakeClient{responses: [][]byte{commentPage("CID", true)}}
	if _, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Content: strings.Repeat("弹", 100)}); err != nil {
		t.Fatal(err)
	}
}

func TestExecuteRejectsUnresolvedResource(t *testing.T) {
	c := &fakeClient{responses: [][]byte{commentPage("", false)}}
	_, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Content: "hi"})
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindBusiness {
		t.Fatalf("err=%v，期望 business", err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("解析失败不应发写入，实际 %d 次", len(c.endpoints))
	}
	if strings.Contains(err.Error(), "http") || strings.Contains(err.Error(), "TOKEN") {
		t.Fatalf("错误文本泄露凭证: %v", err)
	}
}

func TestExecutePropagatesProviderMessage(t *testing.T) {
	c := &fakeClient{responses: [][]byte{
		commentPage("CID", true),
		[]byte(`{"status":1,"err_code":401,"msg":"内容违规"}`),
	}}
	_, err := Execute(context.Background(), c, identity(), Query{Hash: validHash, Content: "hi"})
	if err == nil || !strings.Contains(err.Error(), "内容违规") {
		t.Fatalf("err=%v", err)
	}
}
