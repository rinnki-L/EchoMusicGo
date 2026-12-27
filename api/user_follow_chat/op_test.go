package user_follow_chat

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type mockClient struct {
	calls int
	gotEP apiutil.Endpoint
	raw   []byte
}

func (m *mockClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.calls++
	m.gotEP = ep
	return m.raw, nil
}

func ident() apiutil.Identity {
	return apiutil.Identity{UserID: 7, Token: "unit-test-token-plain", MID: "m", DFID: "d"}
}

func TestConvert(t *testing.T) {
	d, err := Convert([]byte(`{"status":1,"errcode":0,"data":{"msgid":"m1","tag":"t1","addtime":"1700"}}`))
	if err != nil || d.MsgID != "m1" || d.Tag != "t1" || d.AddTime == nil || *d.AddTime != 1700 {
		t.Fatalf("d=%+v err=%v", d, err)
	}
	d2, err := Convert([]byte(`{"status":1,"errcode":0}`))
	if err != nil || d2.MsgID != "" {
		t.Fatalf("无 data 应零值: %+v %v", d2, err)
	}
	if _, err := Convert([]byte(`{"status":0,"errcode":5}`)); err == nil || err.Kind != apierr.KindBusiness || *err.Code != 5 {
		t.Fatalf("business: %v", err)
	}
	if _, err := Convert([]byte(`{"errcode":0}`)); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("缺 status: %v", err)
	}
}

func TestExecuteValidation(t *testing.T) {
	if _, err := Execute(context.Background(), &mockClient{}, ident(), Query{Target: 88, Text: "   "}, 1); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("空文本应 input: %v", err)
	}
	long := strings.Repeat("a", 201)
	if _, err := Execute(context.Background(), &mockClient{}, ident(), Query{Target: 88, Text: long}, 1); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("超 200 字应 input: %v", err)
	}
	if _, err := Execute(context.Background(), &mockClient{}, ident(), Query{Target: 0, Text: "hi"}, 1); err == nil {
		t.Fatal("target=0 应错误")
	}
}

func TestExecuteSendTUIDAndEscape(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"errcode":0,"data":{}}`)}
	if _, err := Execute(context.Background(), m, ident(), Query{Target: 88, Text: "a/b", Nickname: "我"}, 1); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	ep := m.gotEP
	if ep.Path != "/v1/chat/send" || ep.Router != "msg.mobile.kugou.com" || ep.Headers["KG-THash"] != "5d816a0" {
		t.Fatalf("ep=%+v", ep)
	}
	if !strings.Contains(string(ep.Body), `a\/b`) {
		t.Fatalf("body 应转义 /: %s", ep.Body)
	}
	// 转义后仍是合法 JSON。
	var parsed map[string]any
	if err := json.Unmarshal(ep.Body, &parsed); err != nil {
		t.Fatalf("body 不是合法 JSON: %v", err)
	}
	if parsed["tuid"].(float64) != 88 {
		t.Fatalf("tuid=%v", parsed["tuid"])
	}
	if _, hasTag := parsed["tag"]; hasTag {
		t.Fatal("无 tag 时不应含 tag")
	}
	msg := parsed["message"].(map[string]any)
	if msg["alert"] != "a/b" || msg["nickname"] != "我" || msg["msgtype"].(float64) != 201 {
		t.Fatalf("message=%+v", msg)
	}
}

func TestExecuteSendTag(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"errcode":0,"data":{}}`)}
	tag := "chat:88_7"
	if _, err := Execute(context.Background(), m, ident(), Query{Target: 88, Tag: &tag, Text: "hi"}, 1); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	var parsed map[string]any
	_ = json.Unmarshal(m.gotEP.Body, &parsed)
	if parsed["tag"] != "chat:88_7" {
		t.Fatalf("tag=%v", parsed["tag"])
	}
	if _, hasTUID := parsed["tuid"]; hasTUID {
		t.Fatal("有 tag 时不应含 tuid")
	}
}
