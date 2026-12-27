package youth

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apiutil"
)

// 上游 module/youth_audio_cover.rs:60 固定向量：证明 SignedQuery 的键序、编码与
// android 签名盐都与上游逐字节一致。
func TestSignedQueryCoverVector(t *testing.T) {
	got := SignedQuery([][2]string{{"album_audio_id", "32155307"}, {"isCdn", "1"}})
	want := "album_audio_id=32155307&appid=3116&clientver=11621&isCdn=1&signature=04f903862ac3b8b968d3d152de3ad070"
	if got != want {
		t.Fatalf("signed query\n got=%s\nwant=%s", got, want)
	}
}

func TestRequireAccount(t *testing.T) {
	if err := RequireAccount(apiutil.Identity{}); err == nil {
		t.Fatal("anonymous should fail")
	}
	if err := RequireAccount(apiutil.Identity{UserID: 1, Token: "t"}); err != nil {
		t.Fatal(err)
	}
}

func TestID(t *testing.T) {
	if p := ID("abc"); p == nil || *p != "abc" {
		t.Fatalf("string id: %v", p)
	}
	if p := ID(json.Number("12")); p == nil || *p != "12" {
		t.Fatalf("number id: %v", p)
	}
	if p := ID(nil); p != nil {
		t.Fatalf("nil id: %v", p)
	}
}

// fakeDiscovery 捕获 youth.Send/Post 装配出来的端点。
type fakeDiscovery struct {
	eps []apiutil.Endpoint
	raw []byte
	err error
}

func (f *fakeDiscovery) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	return f.raw, f.err
}

func TestCommon(t *testing.T) {
	m := Common(apiutil.Identity{DFID: "d", MID: "m"}, 1700000000)
	if m["appid"] != "3116" || m["clientver"] != "11621" || m["clienttime"] != "1700000000" ||
		m["uuid"] != "-" || m["dfid"] != "d" || m["mid"] != "m" {
		t.Fatalf("common: %+v", m)
	}
}

func TestSendGETAndPOST(t *testing.T) {
	id := apiutil.Identity{UserID: 42, DFID: "d", MID: "m"}
	// 空 body → GET：附 clienttime/uuid 头，AudioExtend 再加 KG-TID:700。
	f := &fakeDiscovery{raw: []byte("{}")}
	if _, err := Send(context.Background(), f, id, apiutil.OriginAudioExtend, "/p", "tag1", "hash1", map[string]string{"a": "b"}, nil); err != nil {
		t.Fatal(err)
	}
	ep := f.eps[0]
	if ep.Method != "GET" || ep.Headers["KG-TID"] != "700" || ep.Headers["clienttime"] == "" || ep.Headers["uuid"] != "-" {
		t.Fatalf("get endpoint: %+v", ep)
	}
	if ep.Headers["User-Agent"] != "Android16-1070-11621-130-0-tag1" || ep.Headers["KG-THash"] != "hash1" || ep.Headers["KG-FAKE"] != "42" {
		t.Fatalf("get headers: %+v", ep.Headers)
	}
	// 有 body → POST + Content-Type；不再加 clienttime/uuid/KG-TID。
	f2 := &fakeDiscovery{raw: []byte("{}")}
	if _, err := Send(context.Background(), f2, id, apiutil.OriginGateway, "/p", "tag2", "h2", map[string]string{}, []byte(`{"x":1}`)); err != nil {
		t.Fatal(err)
	}
	ep2 := f2.eps[0]
	if ep2.Method != "POST" || ep2.Headers["Content-Type"] == "" || ep2.Headers["KG-TID"] != "" || ep2.Headers["clienttime"] != "" {
		t.Fatalf("post endpoint: %+v", ep2)
	}
}

func TestPostRequiresAccount(t *testing.T) {
	f := &fakeDiscovery{}
	if _, err := Post(context.Background(), f, apiutil.Identity{}, "tag", "h", nil, 1); err == nil {
		t.Fatal("anonymous post should fail")
	}
	if len(f.eps) != 0 {
		t.Fatal("no request should be sent when anonymous")
	}
	id := apiutil.Identity{UserID: 7, Token: "t", DFID: "d", MID: "m"}
	f2 := &fakeDiscovery{raw: []byte("{}")}
	if _, err := Post(context.Background(), f2, id, "tag", "h", nil, 1); err != nil {
		t.Fatal(err)
	}
	ep := f2.eps[0]
	if ep.Path != "/recentcollect/classification_youth/v1/tag" || ep.Params["signature"] == "" {
		t.Fatalf("post endpoint: %+v", ep)
	}
}

func TestErrcodeData(t *testing.T) {
	v, err := ErrcodeData([]byte(`{"status":1,"errcode":0,"data":{"k":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := v.(map[string]any); !ok {
		t.Fatalf("want map, got %T", v)
	}
	// downgrade!=0 → business 失败（智能分类暂不可用）。
	if _, err := ErrcodeData([]byte(`{"status":1,"errcode":0,"data":{"downgrade":2}}`)); err == nil {
		t.Fatal("downgrade should fail")
	}
	// status/errcode 业务失败。
	if _, err := ErrcodeData([]byte(`{"status":2,"errcode":5,"data":{}}`)); err == nil {
		t.Fatal("business failure should fail")
	}
	// 非法 JSON → decode 失败。
	if _, err := ErrcodeData([]byte("not json")); err == nil {
		t.Fatal("bad json should fail")
	}
	// 空 data → nil，不报错。
	if v, err := ErrcodeData([]byte(`{"status":1,"errcode":0}`)); err != nil || v != nil {
		t.Fatalf("empty data: v=%v err=%v", v, err)
	}
}

func TestHistoryData(t *testing.T) {
	v, err := HistoryData([]byte(`{"status":1,"error_code":0,"data":[1,2]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := v.([]any); !ok {
		t.Fatalf("want slice, got %T", v)
	}
	if _, err := HistoryData([]byte(`{"status":2,"error_code":7,"data":null}`)); err == nil {
		t.Fatal("failure should fail")
	}
	if _, err := HistoryData([]byte("bad")); err == nil {
		t.Fatal("bad json should fail")
	}
}

func TestAccessors(t *testing.T) {
	if len(Obj(nil)) != 0 {
		t.Fatal("Obj(nil) should be empty map")
	}
	if Obj(map[string]any{"x": 1})["x"] != 1 {
		t.Fatal("Obj unwrap")
	}
	if Arr(nil) != nil {
		t.Fatal("Arr(nil) should be nil")
	}
	if len(Arr([]any{1, 2})) != 2 {
		t.Fatal("Arr unwrap")
	}
	if Text("abc") != "abc" || Text(json.Number("5")) != "5" {
		t.Fatal("Text")
	}
	if n := Number(json.Number("5")); n == nil || *n != 5 {
		t.Fatalf("Number: %v", n)
	}
	if Number("x") != nil {
		t.Fatal("Number(non-numeric) should be nil")
	}
}
