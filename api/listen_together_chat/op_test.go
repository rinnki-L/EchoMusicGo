package listen_together_chat

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

type fakeClient struct {
	ep    apiutil.Endpoint
	resp  []byte
	calls int
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls++
	f.ep = ep
	return f.resp, nil
}

func validID() apiutil.Identity { return apiutil.Identity{UserID: 1, Token: "t"} }

func TestConvertHistory(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"list":[{"msgid":"9007199254740995","uid":"900001","addtime":1699,"is_online":1,"type":0,"message":{"alert":"hi","nickname":"n","img":"https://a/{size}.jpg","msgtype":801,"mextra":2},"rowextra":"x"}],"is_end":1}}`)
	page, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items=%d", len(page.Items))
	}
	m := page.Items[0]
	if m.ID != "9007199254740995" || m.Author.ID != "900001" || m.Author.Name != "n" {
		t.Fatalf("message=%+v", m)
	}
	if m.Author.AvatarURL == nil || *m.Author.AvatarURL != "https://a/240.jpg" {
		t.Fatalf("avatar=%v", m.Author.AvatarURL)
	}
	if m.Text != "hi" || m.MessageTypeCode == nil || *m.MessageTypeCode != 801 || m.KindCode == nil || *m.KindCode != 0 {
		t.Fatalf("content=%+v", m)
	}
	if m.Extension["rowextra"] != "x" {
		t.Fatalf("row ext=%v", m.Extension)
	}
	mextra, _ := m.Extension["message"].(map[string]any)
	if mextra["mextra"] != json.Number("2") {
		t.Fatalf("message ext=%v", m.Extension)
	}
	if page.Ended == nil || !*page.Ended || page.EndedCode == nil || *page.EndedCode != 1 {
		t.Fatalf("ended=%+v", page)
	}
}

func TestConvertEmptyAndUnknown(t *testing.T) {
	page, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"list":{},"is_end":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 || len(page.UnmappedItems) != 0 {
		t.Fatalf("空对象应无条目: %+v", page)
	}

	page, err = Convert([]byte(`{"status":1,"error_code":0,"data":{"list":{"provider":42}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 || len(page.UnmappedItems) != 1 {
		t.Fatalf("未知对象应进 unmapped: %+v", page)
	}
	m, ok := page.UnmappedItems[0].(map[string]any)
	if !ok || m["provider"] != json.Number("42") {
		t.Fatalf("unmapped=%v", page.UnmappedItems)
	}

	// 非对象 data → decode。
	if _, err := Convert([]byte(`{"status":1,"error_code":0,"data":"x"}`)); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("非对象 data 应 decode: %v", err)
	}
}

func TestSendValidationAndBody(t *testing.T) {
	c := &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{"msgid":"123"}}`)}
	if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionSend, RoomID: "r", Text: "   "}); e == nil || e.Kind != apierr.KindInput {
		t.Fatalf("空消息应 input: %+v", e)
	}
	if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionSend, RoomID: "r", Text: strings.Repeat("字", 201)}); e == nil || e.Kind != apierr.KindInput {
		t.Fatalf("超长消息应 input: %+v", e)
	}
	out, e := Execute(context.Background(), c, validID(), Query{Action: ActionSend, RoomID: "r", Text: "  hello  ", Nickname: "n", AvatarURL: "a"})
	if e != nil {
		t.Fatal(e)
	}
	cmd, ok := out.(*domain.ListenTogetherCommandResult)
	if !ok || cmd.MessageID != "123" {
		t.Fatalf("command result=%+v", out)
	}
	if c.ep.Path != "/rmservice/v1/group/chat" {
		t.Fatalf("path=%s", c.ep.Path)
	}
	var body map[string]any
	_ = json.Unmarshal(c.ep.Body, &body)
	if body["biz"] != "1009" || body["groupid"] != "r" {
		t.Fatalf("body=%v", body)
	}
	msg, _ := body["message"].(map[string]any)
	if msg["alert"] != "hello" || msg["msgtype"] != float64(801) || msg["nickname"] != "n" || msg["img"] != "a" {
		t.Fatalf("message=%v", msg)
	}
}

func TestExecuteAnonymous(t *testing.T) {
	c := &fakeClient{}
	if _, e := Execute(context.Background(), c, apiutil.Identity{}, Query{Action: ActionSend, RoomID: "r", Text: "x"}); e == nil || e.Kind != apierr.KindAuthentication || c.calls != 0 {
		t.Fatalf("匿名应 authentication: %+v calls=%d", e, c.calls)
	}
}
