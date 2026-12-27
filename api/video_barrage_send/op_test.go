package video_barrage_send

import (
	"context"
	"strings"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

const validHash = "0123456789abcdef0123456789abcdef"

type fakeClient struct {
	responses [][]byte
	calls     []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	return nil, nil
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls = append(f.calls, ep)
	if len(f.calls) <= len(f.responses) {
		return f.responses[len(f.calls)-1], nil
	}
	return nil, nil
}

func TestExecuteResolvesPoolThenAddsComment(t *testing.T) {
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"err_code":0,"childrenid":"777","current_page":1,"count":1,"list":[{"id":"c1","resource_name":"MV 名","content":"旧弹幕"}]}`),
		[]byte(`{"status":1,"err_code":0}`),
	}}
	ack, err := Execute(context.Background(), c, apiutil.Identity{
		UserID: 42, Token: "tok", MID: "mid", UUID: "uuid", DFID: "dfid",
	}, Query{Hash: validHash, Name: "MV 名", Content: "  好看  "})
	if err != nil {
		t.Fatal(err)
	}
	if ack == nil || !ack.Accepted {
		t.Fatalf("ack=%+v", ack)
	}
	if len(c.calls) != 2 {
		t.Fatalf("请求次数=%d", len(c.calls))
	}
	lookup := c.calls[0]
	if lookup.Params["code"] != "db3664c219a6e350b00ab08d7f723a79" || lookup.Params["extdata"] != validHash {
		t.Fatalf("lookup=%v", lookup.Params)
	}
	sent := c.calls[1]
	if sent.Method != "GET" || sent.Params["r"] != "comments/addcomment" ||
		sent.Params["childrenid"] != "777" || sent.Params["childrenname"] != "MV 名" ||
		sent.Params["ver"] != "1.02" || sent.Params["content"] != "好看" ||
		sent.Params["clientver"] != "11440" || sent.Params["appid"] != "3116" ||
		sent.Params["kugouid"] != "42" || sent.Params["clienttoken"] != "tok" ||
		sent.Params["mid"] != "mid" {
		t.Fatalf("sent=%+v params=%v", sent, sent.Params)
	}
	// 视频弹幕写协议不带 key/clienttime/uuid/dfid。
	for _, forbidden := range []string{"key", "clienttime", "uuid", "dfid"} {
		if _, ok := sent.Params[forbidden]; ok {
			t.Fatalf("不应带 %s：%v", forbidden, sent.Params)
		}
	}
}

func TestExecuteRejectsBeforeNetwork(t *testing.T) {
	cases := []struct {
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{apiutil.Identity{}, Query{Hash: validHash, Content: "x"}, apierr.KindAuthentication},
		{apiutil.Identity{UserID: 42}, Query{Hash: validHash, Content: " "}, apierr.KindInput},
		{apiutil.Identity{UserID: 42}, Query{Hash: validHash, Content: strings.Repeat("字", 101)}, apierr.KindInput},
	}
	for _, tc := range cases {
		c := &fakeClient{}
		_, err := Execute(context.Background(), c, tc.id, tc.q)
		if err == nil {
			t.Fatalf("case %+v 应失败", tc)
		}
		if e := apierr.Coerce(err); e.Kind != tc.kind {
			t.Fatalf("kind=%v，期望 %v", e.Kind, tc.kind)
		}
		if len(c.calls) != 0 {
			t.Fatalf("校验失败不应发请求")
		}
	}
}

func TestExecuteEmptyPoolIsBusinessError(t *testing.T) {
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"err_code":0,"childrenid":"","list":[]}`)}}
	_, err := Execute(context.Background(), c, apiutil.Identity{UserID: 42}, Query{Hash: validHash, Content: "x"})
	if err == nil {
		t.Fatal("空 childrenid 应报业务错误")
	}
	if e := apierr.Coerce(err); e.Kind != apierr.KindBusiness {
		t.Fatalf("kind=%v", e.Kind)
	}
}

func TestHandlerRegistration(t *testing.T) {
	e, ok := api.Lookup(api.OpVideoBarrageSend)
	if !ok {
		t.Fatal("video_barrage_send 未注册")
	}
	if _, ok := e.NewQuery().(*Query); !ok {
		t.Fatalf("NewQuery=%T", e.NewQuery())
	}
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"err_code":0,"childrenid":"1","list":[]}`),
		[]byte(`{"status":1,"err_code":0}`),
	}}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{UserID: 42}, &Query{Hash: validHash, Content: "hi"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{UserID: 42}, "wrong"); err == nil {
		t.Fatal("查询类型不匹配应失败")
	}
}
