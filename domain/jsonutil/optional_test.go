package jsonutil

import (
	"encoding/json"
	"math"
	"testing"
)

// 防的回归：optional 系列把坏值当 0/空串，或 u32/i32 不做范围检查。
func TestOptionalScalars(t *testing.T) {
	if v := OptionalUint(json.Number("42")); v == nil || *v != 42 {
		t.Fatalf("OptionalUint=%v", v)
	}
	if v := OptionalUint("bad"); v != nil {
		t.Fatalf("坏值应 nil: %v", *v)
	}
	if v := OptionalUint32("4294967295"); v == nil || *v != math.MaxUint32 {
		t.Fatalf("OptionalUint32 max=%v", v)
	}
	if v := OptionalUint32("4294967296"); v != nil {
		t.Fatalf("u32 溢出应 nil: %v", *v)
	}
	if v := OptionalInt32("-2147483648"); v == nil || *v != math.MinInt32 {
		t.Fatalf("OptionalInt32 min=%v", v)
	}
	if v := OptionalInt32("2147483648"); v != nil {
		t.Fatalf("i32 溢出应 nil: %v", *v)
	}
	if v := OptionalFloat("1.5"); v == nil || *v != 1.5 {
		t.Fatalf("OptionalFloat=%v", v)
	}
	if v := OptionalBool("true"); v == nil || !*v {
		t.Fatalf("OptionalBool=%v", v)
	}
	if v := OptionalText(json.Number("123")); v == nil || *v != "123" {
		t.Fatalf("OptionalText=%v", v)
	}
}

// 防的回归：strict optional 把读不懂的值吞成 nil（上游要求硬失败）。
func TestStrictOptionalDistinguishesNilFromBad(t *testing.T) {
	if v, err := StrictOptionalUint(nil); err != nil || v != nil {
		t.Fatalf("null 应 nil,nil: %v,%v", v, err)
	}
	if v, err := StrictOptionalUint(json.Number("7")); err != nil || v == nil || *v != 7 {
		t.Fatalf("合法值: %v,%v", v, err)
	}
	if _, err := StrictOptionalUint("bad"); err == nil {
		t.Fatal("坏值应报错")
	}
	if v, err := StrictOptionalInt(nil); err != nil || v != nil {
		t.Fatalf("null 应 nil,nil: %v,%v", v, err)
	}
	if _, err := StrictOptionalInt("bad"); err == nil {
		t.Fatal("坏值应报错")
	}
}

// 防的回归：List 把 null/{} 当错误，或坏元素被静默跳过。
func TestListProtocolShapes(t *testing.T) {
	if got, err := List[string](nil); err != nil || len(got) != 0 {
		t.Fatalf("null 应空列表: %v,%v", got, err)
	}
	if got, err := List[string](map[string]any{}); err != nil || len(got) != 0 {
		t.Fatalf("空对象应空列表: %v,%v", got, err)
	}
	if got, err := List[string]([]any{"a", "b"}); err != nil || len(got) != 2 || got[1] != "b" {
		t.Fatalf("正常列表: %v,%v", got, err)
	}
	if _, err := List[string]([]any{"a", map[string]any{}}); err == nil {
		t.Fatal("坏元素应让整行失败")
	}
	if _, err := List[string]("not-a-list"); err == nil {
		t.Fatal("非列表应报错")
	}
}

// 防的回归：metadata map 单条坏值连坐整张 map，或非对象被当成空 map 之外的值。
func TestOptionalMapAndObject(t *testing.T) {
	got := OptionalMap[uint64](map[string]any{"ok": json.Number("1"), "bad": "x"})
	if got["ok"] == nil || *got["ok"] != 1 {
		t.Fatalf("好条目丢失: %v", got["ok"])
	}
	if v, present := got["bad"]; !present || v != nil {
		t.Fatalf("坏条目应保留为 nil: %v", got)
	}
	if OptionalMap[uint64]("not-object") != nil {
		t.Fatal("非对象应 nil")
	}
	if m := NumberMap[uint64]("not-object"); m == nil || len(m) != 0 {
		t.Fatalf("NumberMap 非对象应空 map: %v", m)
	}
	if v := Object[uint64]("bad"); v != 0 {
		t.Fatalf("Object 坏值应零值: %d", v)
	}
}
