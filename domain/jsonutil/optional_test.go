package jsonutil

import (
	"testing"
)

func TestOptionalHelpers(t *testing.T) {
	if got := OptionalUint("281629629091840"); got == nil || *got != 281629629091840 {
		t.Errorf("OptionalUint 指数字符串: %v", got)
	}
	if got := OptionalUint("1.25"); got != nil {
		t.Errorf("非整数应 nil: %v", *got)
	}
	if got := OptionalUint32("4294967296"); got != nil {
		t.Errorf("u32 溢出应 nil: %v", *got)
	}
	if got := OptionalInt("-9223372036854775808"); got == nil || *got != -9223372036854775808 {
		t.Errorf("OptionalInt 下界: %v", got)
	}
	if got := OptionalInt32("2147483648"); got != nil {
		t.Errorf("i32 溢出应 nil: %v", *got)
	}
	if got := OptionalText(123); got == nil || *got != "123" {
		t.Errorf("OptionalText 数字: %v", got)
	}
	if got := OptionalText(nil); got != nil {
		t.Errorf("null 文本应 nil: %v", got)
	}
	if got := OptionalBool("1"); got == nil || !*got {
		t.Errorf("OptionalBool \"1\": %v", got)
	}
	if got := OptionalFloat("123.45"); got == nil || *got != 123.45 {
		t.Errorf("OptionalFloat: %v", got)
	}
}

func TestStrictOptionalHelpers(t *testing.T) {
	v, err := StrictOptionalUint(nil)
	if err != nil || v != nil {
		t.Errorf("null → nil 无错: %v, %v", v, err)
	}
	v, err = StrictOptionalUint("5")
	if err != nil || v == nil || *v != 5 {
		t.Errorf("数值字符串: %v, %v", v, err)
	}
	if _, err = StrictOptionalUint("abc"); err == nil {
		t.Error("存在但不可读必须报错")
	}
}

func TestListHelper(t *testing.T) {
	root, _ := Parse([]byte(`["a","b"]`))
	items, err := List[string](root)
	if err != nil || len(items) != 2 {
		t.Fatalf("List = %v, %v", items, err)
	}
	for _, shape := range []string{`null`, `{}`, `[]`} {
		items, err := List[string](mustParse(shape))
		if err != nil || len(items) != 0 {
			t.Errorf("List(%s) = %v, %v; 期望空", shape, items, err)
		}
	}
	if _, err := List[string](mustParse(`{"a":1}`)); err == nil {
		t.Error("非空对象应报错")
	}
	if _, err := List[string](mustParse(`[{}]`)); err == nil {
		t.Error("坏元素应报错")
	}
}

func TestMapHelpers(t *testing.T) {
	// optional_map：坏条目 → nil，其余保留
	m := OptionalMap[uint64](mustParse(`{"known":"2","other":{"x":1}}`))
	if m["known"] == nil || *m["known"] != 2 {
		t.Errorf(`m["known"] = %v`, m["known"])
	}
	if entry, ok := m["other"]; !ok || entry != nil {
		t.Errorf(`m["other"] 应为 nil 条目: %v (存在=%v)`, entry, ok)
	}
	if OptionalMap[uint64](mustParse(`null`)) != nil {
		t.Error("非对象 → nil map")
	}
	// number_map：非对象 → 空 map
	if got := NumberMap[uint64](mustParse(`null`)); got == nil || len(got) != 0 {
		t.Errorf("NumberMap(null) = %v", got)
	}
}

func TestObjectHelper(t *testing.T) {
	type target struct {
		Hash string  `json:"hash"`
		Size *uint64 `json:"size"`
	}
	got := Object[target](mustParse(`{"hash":"abc","size":"100"}`))
	if got.Hash != "abc" || got.Size == nil || *got.Size != 100 {
		t.Errorf("Object = %+v", got)
	}
	// 失败 → 零值，绝不失败
	got = Object[target](mustParse(`"not-an-object"`))
	if got.Hash != "" || got.Size != nil {
		t.Errorf("Object 坏值应零值: %+v", got)
	}
}

func mustParse(s string) any {
	v, err := Parse([]byte(s))
	if err != nil {
		panic(err)
	}
	return v
}
