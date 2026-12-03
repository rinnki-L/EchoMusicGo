package jsonutil

import (
	"encoding/json"
	"testing"
)

// 防的回归：map/RawMessage/null 三类字段在重构 assign 时被漏掉或误判。
func TestDecodeMapRawMessageAndNullPaths(t *testing.T) {
	var out struct {
		Raw   json.RawMessage   `json:"raw"`
		Map   map[string]uint64 `json:"map"`
		Ptr   *uint64           `json:"ptr"`
		Slice []string          `json:"slice"`
	}
	raw := []byte(`{"raw":{"a":1},"map":{"x":1,"y":"2"},"ptr":null,"slice":["a","b"]}`)
	if err := Decode(raw, &out); err != nil {
		t.Fatal(err)
	}
	if string(out.Raw) != `{"a":1}` {
		t.Fatalf("raw=%s", out.Raw)
	}
	if out.Map["x"] != 1 || out.Map["y"] != 2 {
		t.Fatalf("map=%v", out.Map)
	}
	if out.Ptr != nil {
		t.Fatalf("null 应保持 nil: %v", *out.Ptr)
	}
	if len(out.Slice) != 2 || out.Slice[1] != "b" {
		t.Fatalf("slice=%v", out.Slice)
	}
}

// 防的回归：FromValue 对非字节 IR 的入口被破坏，或 map 的 key 类型取错。
func TestFromValueMapAndNull(t *testing.T) {
	var out struct {
		Map map[string]string `json:"map"`
		Ptr *uint64           `json:"ptr"`
	}
	ir, err := Parse([]byte(`{"map":{"a":1,"b":"x"},"ptr":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := FromValue(ir, &out); err != nil {
		t.Fatal(err)
	}
	if out.Map["a"] != "1" || out.Map["b"] != "x" || out.Ptr != nil {
		t.Fatalf("out=%+v", out)
	}
}
