package jsonutil

import (
	"testing"
)

// 指针字段 = 上游 Option<T> + response::optional：即使在列表元素里，
// 坏值也只能变成 nil，不能连坐整条响应。
func TestOptionalPointerFieldInsideListToleratesBadValue(t *testing.T) {
	raw := []byte(`{"list":[{"size":"","nested":{"id":{}}}]}`)
	var out struct {
		List []struct {
			Size   *uint64 `json:"size"`
			Nested *struct {
				ID string `json:"id"`
			} `json:"nested"`
		} `json:"list"`
	}
	if err := Decode(raw, &out); err != nil {
		t.Fatalf("可选指针字段不应让整条失败: %v", err)
	}
	if len(out.List) != 1 || out.List[0].Size != nil || out.List[0].Nested != nil {
		t.Fatalf("坏值应落 nil: %+v", out.List)
	}
}

// 纯十进制整数超出 uint64 是"值越界"：optional 也必须硬失败，
// 不能被吞成 nil（对齐 response_properties overflow_is_an_error）。
func TestOverflowingIntegerInsideListFails(t *testing.T) {
	raw := []byte(`{"list":[{"size":18446744073709551616}]}`)
	var out struct {
		List []struct {
			Size *uint64 `json:"size"`
		} `json:"list"`
	}
	if err := Decode(raw, &out); err == nil {
		t.Fatal("超出 uint64 的整数应报错")
	}
}

// 严格容器里的必填字符串仍要拒绝对象，避免把结构化错误静默成空串。
func TestRequiredStringInsideListStaysStrict(t *testing.T) {
	raw := []byte(`{"list":[{"name":{}}]}`)
	var out struct {
		List []struct {
			Name string `json:"name"`
		} `json:"list"`
	}
	if err := Decode(raw, &out); err == nil {
		t.Fatal("列表元素里的必填字符串不应接受对象")
	}
}

// 根级字符串字段是 text 语义：对象等非文本形态落空串。
func TestRootStringFieldUsesTextSemantics(t *testing.T) {
	var out struct {
		Name string `json:"name"`
	}
	if err := Decode([]byte(`{"name":{}}`), &out); err != nil {
		t.Fatalf("根级文本字段应宽容: %v", err)
	}
	if out.Name != "" {
		t.Fatalf("name=%q", out.Name)
	}
}

// 负数字符串进入无符号 optional 字段：类型不符，按 nil 处理而非越界。
func TestNegativeStringToOptionalUintStaysNil(t *testing.T) {
	raw := []byte(`{"list":[{"size":"-1"}]}`)
	var out struct {
		List []struct {
			Size *uint64 `json:"size"`
		} `json:"list"`
	}
	if err := Decode(raw, &out); err != nil {
		t.Fatalf("负数字符串不应让整条失败: %v", err)
	}
	if out.List[0].Size != nil {
		t.Fatalf("size=%v", *out.List[0].Size)
	}
}
