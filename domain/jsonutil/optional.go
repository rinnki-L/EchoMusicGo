package jsonutil

import (
	"fmt"
	"reflect"
)

// 标量级解码助手：供 M1/M2/M3 在 wire 结构体字段级直接调用，与上游
// response.rs 的 deserialize_with 函数一一对应，不要各线自写。

// OptionalUint 对齐 response::optional::<u64>：null/不可解析 → nil。
func OptionalUint(v any) *uint64 {
	if u, ok := Unsigned(v); ok {
		return &u
	}
	return nil
}

// OptionalUint32 对齐 response::optional::<u32>。
func OptionalUint32(v any) *uint32 {
	if u, ok := Unsigned(v); ok && u <= 0xFFFF_FFFF {
		u32 := uint32(u)
		return &u32
	}
	return nil
}

// OptionalInt 对齐 response::optional::<i64>。
func OptionalInt(v any) *int64 {
	if i, ok := Signed(v); ok {
		return &i
	}
	return nil
}

// OptionalInt32 对齐 response::optional::<i32>。
func OptionalInt32(v any) *int32 {
	if i, ok := Signed(v); ok && i >= -0x8000_0000 && i <= 0x7FFF_FFFF {
		i32 := int32(i)
		return &i32
	}
	return nil
}

// OptionalFloat 对齐 response::optional::<f64>。
func OptionalFloat(v any) *float64 {
	if f, ok := Float(v); ok {
		return &f
	}
	return nil
}

// OptionalBool 对齐 response::optional::<bool>。
func OptionalBool(v any) *bool {
	if b, ok := Bool(v); ok {
		return &b
	}
	return nil
}

// OptionalText 对齐 response::optional::<String>：数字 → 精确文本；
// 其余不可解码形态 → nil。
func OptionalText(v any) *string {
	if s, ok := Text(v); ok {
		return &s
	}
	return nil
}

// StrictOptionalUint 对齐 response::strict_optional::<u64>：null → nil，
// 存在但不可读 → 错误（不能把读不懂的值变成成功确认）。
func StrictOptionalUint(v any) (*uint64, error) {
	if v == nil {
		return nil, nil
	}
	if u, ok := Unsigned(v); ok {
		return &u, nil
	}
	return nil, fmt.Errorf("jsonutil: 无法解码接口响应字段（数值）")
}

// StrictOptionalInt 对齐 response::strict_optional::<i64>。
func StrictOptionalInt(v any) (*int64, error) {
	if v == nil {
		return nil, nil
	}
	if i, ok := Signed(v); ok {
		return &i, nil
	}
	return nil, fmt.Errorf("jsonutil: 无法解码接口响应字段（数值）")
}

// List 对齐 response::list::<T>：null/空对象 → 空 slice（不失败）；
// 数组元素严格解码，坏元素失败整行。
func List[T any](v any) ([]T, error) {
	if v == nil {
		return []T{}, nil
	}
	if m, ok := v.(map[string]any); ok && len(m) == 0 {
		return []T{}, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("jsonutil: 无法解码接口响应字段（应为列表）")
	}
	out := make([]T, len(arr))
	for i, e := range arr {
		if err := assign(reflect.ValueOf(&out[i]).Elem(), e, true, fmt.Sprintf("[%d]", i)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// OptionalMap 对齐 response::optional_map::<T>：非对象 → nil map；
// 单条坏值 → nil 条目，其余保留。
func OptionalMap[T any](v any) map[string]*T {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]*T, len(obj))
	for key, e := range obj {
		if ptr, ok := decodePointer[T](e); ok {
			out[key] = ptr
		} else {
			out[key] = nil
		}
	}
	return out
}

// NumberMap 对齐 response::number_map::<T>：OptionalMap 的 unwrap_or_default，
// 非对象 → 空 map。
func NumberMap[T any](v any) map[string]*T {
	if m := OptionalMap[T](v); m != nil {
		return m
	}
	return map[string]*T{}
}

// Object 对齐 response::object::<T>：解码失败 → 零值，绝不失败。
func Object[T any](v any) T {
	var out T
	_ = assign(reflect.ValueOf(&out).Elem(), v, true, "")
	return out
}

// decodePointer 宽容地把 IR 值解码为 *T（失败 → false）。
func decodePointer[T any](v any) (*T, bool) {
	var out T
	if err := assign(reflect.ValueOf(&out).Elem(), v, true, ""); err != nil {
		return nil, false
	}
	return &out, true
}
