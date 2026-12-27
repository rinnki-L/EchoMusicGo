package blacklist

import (
	"context"
	"encoding/json"
	"testing"

	"probe/api/blacklist_list"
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

func TestConvertAck(t *testing.T) {
	ack, err := Convert([]byte(`{"status":1,"error_code":0}`))
	if err != nil || !ack.Updated {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":30001}`)); err == nil ||
		err.Kind != apierr.KindBusiness || *err.Code != 30001 {
		t.Fatalf("business: %v", err)
	}
	if _, err := Convert([]byte(`{"status":1}`)); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("缺 error_code 应 decode: %v", err)
	}
}

func TestExecuteSongAdd(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0}`)}
	mix := "mix-1"
	q := Query{Label: blacklist_list.LabelSong, Key: "ABCDEF0123456789ABCDEF0123456789", Name: "某歌", MixSongID: &mix}
	ack, err := Execute(context.Background(), m, ident(), q, 1700000000)
	if err != nil || !ack.Updated {
		t.Fatalf("Execute: %v", err)
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginRelationUser || ep.Path != "/v1/edit_list_items" {
		t.Fatalf("ep=%+v", ep)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["action"] != "add" {
		t.Fatalf("action=%v", body["action"])
	}
	items := body["items"].([]any)
	item := items[0].(map[string]any)
	if item["k"] != "abcdef0123456789abcdef0123456789" {
		t.Fatalf("key 应小写: %v", item["k"])
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(item["v"].(string)), &value); err != nil {
		t.Fatalf("v 不是 JSON 字符串: %v", err)
	}
	if value["n"] != "某歌" || value["m"] != "mix-1" || value["t"] != "1700000000" {
		t.Fatalf("value=%+v", value)
	}
}

func TestExecuteSingerDelete(t *testing.T) {
	m := &mockClient{raw: []byte(`{"status":1,"error_code":0}`)}
	q := Query{Label: blacklist_list.LabelSinger, Key: "88", Name: "某歌手", Remove: true}
	if _, err := Execute(context.Background(), m, ident(), q, 1); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	var body map[string]any
	_ = json.Unmarshal(m.gotEP.Body, &body)
	if body["action"] != "delete" {
		t.Fatalf("action=%v", body["action"])
	}
	item := body["items"].([]any)[0].(map[string]any)
	var value map[string]any
	_ = json.Unmarshal([]byte(item["v"].(string)), &value)
	if _, hasM := value["m"]; hasM {
		t.Fatal("singer 不应含 m 字段")
	}
}

func TestExecuteInvalidKeys(t *testing.T) {
	cases := []Query{
		{Label: blacklist_list.LabelSong, Key: "short"},
		{Label: blacklist_list.LabelSong, Key: "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"},
		{Label: blacklist_list.LabelSinger, Key: "000"},
		{Label: blacklist_list.LabelSinger, Key: "12a"},
		{Label: blacklist_list.LabelSinger, Key: ""},
		{Label: "bogus", Key: "1"},
	}
	for _, q := range cases {
		m := &mockClient{}
		if _, err := Execute(context.Background(), m, ident(), q, 1); err == nil {
			t.Fatalf("期望 input 错误: %+v", q)
		} else if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%+v: %v", q, err)
		}
		if m.calls != 0 {
			t.Fatalf("%+v: 不应发请求", q)
		}
	}
}
