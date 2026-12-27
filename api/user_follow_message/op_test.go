package user_follow_message

import (
	"context"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type mockClient struct {
	gotEPs []apiutil.Endpoint
	raws   [][]byte
}

func (m *mockClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.gotEPs = append(m.gotEPs, ep)
	idx := len(m.gotEPs) - 1
	if idx < len(m.raws) {
		return m.raws[idx], nil
	}
	return []byte(`{"status":1,"errcode":0,"list":[],"is_end":1}`), nil
}

func ident() apiutil.Identity {
	return apiutil.Identity{UserID: 7, Token: "unit-test-token-plain", MID: "m", DFID: "d"}
}

func TestConvertRecordsAndUnmapped(t *testing.T) {
	raw := `{"status":1,"errcode":0,"is_end":1,"list":[
{"msgid":"a","uid":5,"addtime":100,"tag":"chat:8_5","message":{"msgtype":201,"alert":"hi","nickname":"A"}},
{"msgid":"b","uid":7,"addtime":200,"message":{"msgtype":201,"alert":"yo","nickname":"B"}},
{"msgid":"c","uid":9,"message":{"msgtype":202,"alert":"unsupported"}},
{"msgid":"d","uid":0,"message":{"msgtype":201,"alert":"nobody"}},
42
]}`
	h, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if len(h.Records) != 2 {
		t.Fatalf("records=%d", len(h.Records))
	}
	// 最新在前 → 倒序后最早在前：b(200) 先于 a(100)？实际记录数组 [a,b] 反转 → [b,a]
	if h.Records[0].ID != "b" || h.Records[1].ID != "a" {
		t.Fatalf("顺序=%v", h.Records)
	}
	if h.Records[1].SenderID != 5 || h.Records[1].Text != "hi" || h.Records[1].SenderNickname != "A" {
		t.Fatalf("rec a=%+v", h.Records[1])
	}
	if h.Tag == nil || *h.Tag != "chat:8_5" {
		t.Fatalf("tag=%v", h.Tag)
	}
	if h.Ended == nil || !*h.Ended {
		t.Fatalf("ended=%v", h.Ended)
	}
	if len(h.UnmappedRecords) != 3 {
		t.Fatalf("unmapped=%d", len(h.UnmappedRecords))
	}
}

func TestConvertBusinessAndDecode(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"errcode":5,"list":[]}`)); err == nil || err.Kind != apierr.KindBusiness || *err.Code != 5 {
		t.Fatalf("business: %v", err)
	}
	for _, raw := range []string{
		`{"errcode":0,"list":[]}`,
		`{"status":1,"errcode":0,"list":"x"}`,
		`{"status":1,"errcode":0,"is_end":"bad"}`,
	} {
		if _, err := Convert([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}

func TestMerge(t *testing.T) {
	a := &History{
		Records: []Message{{ID: "x", SentAtSeconds: u64(200)}, {ID: "y", SentAtSeconds: u64(100)}},
		Tag:     str("t1"), Ended: boolp(true),
	}
	b := &History{
		Records: []Message{{ID: "y", SentAtSeconds: u64(100)}, {ID: "z", SentAtSeconds: u64(300)}, {ID: "", SentAtSeconds: u64(50)}},
		Ended:   boolp(true),
	}
	m := Merge(a, b)
	if m.Tag == nil || *m.Tag != "t1" {
		t.Fatalf("tag=%v", m.Tag)
	}
	// 去重 x,y,z,''（y 重复），按时间升序：''(50),y(100),x(200),z(300)
	if len(m.Records) != 4 {
		t.Fatalf("records=%d: %+v", len(m.Records), m.Records)
	}
	if m.Records[0].ID != "" || m.Records[1].ID != "y" || m.Records[2].ID != "x" || m.Records[3].ID != "z" {
		t.Fatalf("order=%+v", m.Records)
	}
	if m.Ended == nil || !*m.Ended {
		t.Fatalf("ended=%v", m.Ended)
	}
}

func TestMergeEndedUnknown(t *testing.T) {
	m := Merge(&History{Ended: boolp(true)}, &History{Ended: nil})
	if m.Ended != nil {
		t.Fatalf("任一未知应 nil: %v", m.Ended)
	}
}

func TestExecuteTagSingleRequest(t *testing.T) {
	m := &mockClient{raws: [][]byte{[]byte(`{"status":1,"errcode":0,"list":[],"is_end":1}`)}}
	tag := "chat:88_7"
	if _, err := Execute(context.Background(), m, ident(), Query{Target: 88, Tag: &tag}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(m.gotEPs) != 1 {
		t.Fatalf("requests=%d", len(m.gotEPs))
	}
	ep := m.gotEPs[0]
	if ep.Path != "/msg.mobile/v3/msgtag/history" || ep.Method != "GET" || ep.Params["tag"] != "chat:88_7" {
		t.Fatalf("ep=%+v", ep)
	}
	if ep.Params["pagesize"] != "30" || ep.Params["maxid"] != "0" || ep.Params["filter"] != "1" {
		t.Fatalf("params=%+v", ep.Params)
	}
}

func TestExecuteTwoRequestsMerge(t *testing.T) {
	incoming := `{"status":1,"errcode":0,"is_end":1,"list":[{"msgid":"a","uid":5,"addtime":100,"tag":"chat:88_7","message":{"msgtype":201,"alert":"hi","nickname":"A"}}]}`
	outgoing := `{"status":1,"errcode":0,"is_end":1,"list":[{"msgid":"b","uid":7,"addtime":200,"message":{"msgtype":201,"alert":"yo","nickname":"B"}}]}`
	m := &mockClient{raws: [][]byte{[]byte(incoming), []byte(outgoing)}}
	h, err := Execute(context.Background(), m, ident(), Query{Target: 88})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(m.gotEPs) != 2 {
		t.Fatalf("requests=%d（应双向各一次）", len(m.gotEPs))
	}
	if m.gotEPs[0].Params["tag"] != "chat:88_7" || m.gotEPs[1].Params["tag"] != "chat:7_88" {
		t.Fatalf("tags=%q,%q", m.gotEPs[0].Params["tag"], m.gotEPs[1].Params["tag"])
	}
	if len(h.Records) != 2 || h.Records[0].ID != "a" || h.Records[1].ID != "b" {
		t.Fatalf("records=%+v", h.Records)
	}
	if !strings.Contains(m.gotEPs[0].Params["tag"], "_") {
		t.Fatal("tag 形态异常")
	}
}

func TestExecuteValidation(t *testing.T) {
	if _, err := Execute(context.Background(), &mockClient{}, ident(), Query{Target: 0}); err == nil {
		t.Fatal("target=0 应错误")
	}
	if _, err := Execute(context.Background(), &mockClient{}, apiutil.Identity{Token: "t", MID: "m", DFID: "d"}, Query{Target: 1}); err == nil {
		t.Fatal("期望未登录")
	}
}

func u64(v uint64) *uint64 { return &v }
func str(v string) *string { return &v }
func boolp(v bool) *bool   { return &v }
