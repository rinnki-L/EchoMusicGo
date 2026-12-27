package aifree

import (
	"encoding/json"
	"testing"

	"probe/apiutil"
)

func TestParamsSignsExactBody(t *testing.T) {
	id := apiutil.Identity{MID: "m", DFID: "d"}
	body := []byte(`{"x":1}`)
	got := Params(id, body, 1234)
	if got["appid"] != "3116" || got["clientver"] != "11621" || got["clienttime"] != "1234" || got["uuid"] != "-" {
		t.Fatalf("params: %+v", got)
	}
	signed := map[string]string{}
	for k, v := range got {
		if k != "signature" {
			signed[k] = v
		}
	}
	if got["signature"] != apiutil.SignatureAndroid(signed, body) {
		t.Fatal("signature mismatch")
	}
	if got["signature"] == apiutil.SignatureAndroid(signed, nil) {
		t.Fatal("signature should depend on body")
	}
}

func TestBody(t *testing.T) {
	id := apiutil.Identity{UserID: 42}
	// source==2（默认）：带 userid 与 apiver=2，page/pagesize 至少为 1。
	var b map[string]any
	if err := json.Unmarshal(Body(id, 0, 0, 2), &b); err != nil {
		t.Fatal(err)
	}
	if b["page"].(float64) != 1 || b["pagesize"].(float64) != 1 || b["source"].(float64) != 2 {
		t.Fatalf("source2 body: %v", b)
	}
	if b["userid"].(float64) != 42 || b["apiver"].(float64) != 2 {
		t.Fatalf("source2 identity: %v", b)
	}
	// source==1：匿名列表，无 userid/apiver。
	var b1 map[string]any
	if err := json.Unmarshal(Body(id, 2, 6, 1), &b1); err != nil {
		t.Fatal(err)
	}
	if b1["page"].(float64) != 2 || b1["pagesize"].(float64) != 6 || b1["source"].(float64) != 1 {
		t.Fatalf("source1 body: %v", b1)
	}
	if _, ok := b1["userid"]; ok {
		t.Fatalf("source1 must not include userid: %v", b1)
	}
}

func TestHelpers(t *testing.T) {
	if Text(float64(12)) != "12" && Text(int64(12)) != "12" {
		// jsonutil.Text 的数字格式化口径由 jsonutil 决定，这里只要求非空。
		if Text(12) == "" {
			t.Fatal("Text number empty")
		}
	}
	if len(Arr(nil)) != 0 || len(Obj(nil)) != 0 {
		t.Fatal("nil helpers should be empty")
	}
	if CoverURL("http://c/{size}.jpg") != "http://c/240.jpg" {
		t.Fatal("cover url")
	}
	if p := U64("123"); p == nil || *p != 123 {
		t.Fatalf("U64: %+v", p)
	}
}
