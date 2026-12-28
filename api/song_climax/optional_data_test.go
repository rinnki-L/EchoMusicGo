package song_climax

import "testing"

// TestConvertOptionalDataNonList 对齐 song_climax.rs 的 Option<Vec<Item>>：
// data 为非列表对象/字符串/数字时 optional 退化为空，不应整条 decode 失败。
func TestConvertOptionalDataNonList(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":{"a":1}}`,
		`{"status":1,"error_code":0,"data":"x"}`,
		`{"status":1,"error_code":0,"data":123}`,
		`{"status":1,"error_code":0,"data":{}}`,
	} {
		got, err := Convert([]byte(raw))
		if err != nil {
			t.Fatalf("%s -> %v，可选 data 不应报 decode 错误", raw, err)
		}
		if len(got) != 0 {
			t.Fatalf("%s -> %+v，应退化为空列表", raw, got)
		}
	}
}

// TestConvertOptionalDataNullElement 对齐 Option<Vec<Item>>：数组里的 null
// 是 Vec<Item> 解码失败，整个 data 应退化为空，不能只跳过 null 保留后面的段。
func TestConvertOptionalDataNullElement(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[null,{"start_time":"1000"}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatalf("null 元素不应报 decode: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("null 元素应让 data 整体为空: %+v", got)
	}
}

// TestConvertDataArrayWithBadElementIsOptional 数组整体可解但元素坏时，optional
// 语义下也退化为空列表。
func TestConvertDataArrayWithBadElementIsOptional(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":["bad"]}`))
	if err != nil {
		t.Fatalf("坏元素不应报 decode: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("坏元素应退化为空: %+v", got)
	}
}
