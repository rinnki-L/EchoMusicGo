package song_barrage_send

import (
	"context"
	"encoding/json"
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

func lookupPage() []byte {
	return []byte(`{"status":1,"err_code":0,"childrenid":"154262","current_page":1,"count":1,"list":[{"id":"c1","special_child_name":"龙战骑士","content":"旧弹幕"}]}`)
}

func TestExecuteResolvesBarragePoolThenSubmits(t *testing.T) {
	c := &fakeClient{responses: [][]byte{lookupPage(), []byte(`{"status":1,"err_code":0}`)}}
	ack, err := Execute(context.Background(), c, apiutil.Identity{
		UserID: 42, Token: "tok", MID: "mid", UUID: "uuid", DFID: "dfid",
	}, Query{Hash: validHash, Content: "  离线协议 🎵  "})
	if err != nil {
		t.Fatal(err)
	}
	if ack == nil || !ack.Accepted {
		t.Fatalf("ack=%+v", ack)
	}
	if len(c.calls) != 2 {
		t.Fatalf("请求次数=%d，期望 2（先解析后提交）", len(c.calls))
	}
	lookup := c.calls[0]
	if lookup.Params["code"] != "articulossong" || lookup.Params["extdata"] != validHash ||
		lookup.Params["p"] != "1" || lookup.Params["pagesize"] != "1" {
		t.Fatalf("lookup params=%v", lookup.Params)
	}
	sent := c.calls[1]
	if sent.Method != "POST" || sent.Params["r"] != "commentsv3/add" ||
		sent.Params["code"] != "articulossong" || sent.Params["childrenid"] != "154262" {
		t.Fatalf("sent=%+v", sent)
	}
	// name 为空时回退第一行 resource_name。
	if sent.Params["childrenname"] != "龙战骑士" {
		t.Fatalf("childrenname=%q", sent.Params["childrenname"])
	}
	var body struct {
		Data struct {
			Content      string  `json:"content"`
			AlbumAudioID *uint64 `json:"album_audio_id"`
			Images       []any   `json:"images"`
		} `json:"data"`
	}
	if err := json.Unmarshal(sent.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Content != "离线协议 🎵" || body.Data.AlbumAudioID != nil || len(body.Data.Images) != 0 {
		t.Fatalf("body=%+v", body)
	}
}

func TestExecuteRejectsBeforeNetwork(t *testing.T) {
	cases := []struct {
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{apiutil.Identity{}, Query{Hash: validHash, Content: "x"}, apierr.KindAuthentication},
		{apiutil.Identity{UserID: 42}, Query{Hash: validHash, Content: "   "}, apierr.KindInput},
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
			t.Fatalf("校验失败不应发请求，实际 %d 次", len(c.calls))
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
	if len(c.calls) != 1 {
		t.Fatalf("不应继续提交，实际 %d 次", len(c.calls))
	}
}

func TestHandlerRegistration(t *testing.T) {
	e, ok := api.Lookup(api.OpSongBarrageSend)
	if !ok {
		t.Fatal("song_barrage_send 未注册")
	}
	if _, ok := e.NewQuery().(*Query); !ok {
		t.Fatalf("NewQuery=%T", e.NewQuery())
	}
	c := &fakeClient{responses: [][]byte{lookupPage(), []byte(`{"status":1,"err_code":0}`)}}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{UserID: 42}, &Query{Hash: validHash, Content: "hi"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Handler(context.Background(), c, apiutil.Identity{UserID: 42}, "wrong"); err == nil {
		t.Fatal("查询类型不匹配应失败")
	}
}
