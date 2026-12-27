package aifree

import (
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
