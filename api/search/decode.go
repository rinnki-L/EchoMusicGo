package search

import (
	"fmt"
	"reflect"

	"probe/domain/jsonutil"
)

// decodeFrom 把 jsonutil.Parse 产出的 IR 值填入目标结构体。
//
// 与 jsonutil.FromValue 语义一致（可选指针宽容、字符串 text 语义、
// 列表 null→空 slice），但修正其指针字段赋值：上游 domain/jsonutil/decode.go:51
// 把非指针 elem Set 进指针字段会 panic（M0 未修复），本线不得改 domain/，
// 故在 api/search 内部使用本函数。标量转换完全复用 M0 的 jsonutil 助手，
// 不重复实现解码原语（契约 §5）。
func decodeFrom(src any, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("search: 解码目标必须是非 nil 指针")
	}
	return assignValue(rv.Elem(), src)
}

func assignValue(dv reflect.Value, src any) error {
	if src == nil {
		return assignNull(dv)
	}
	switch dv.Kind() {
	case reflect.Pointer:
		elem := reflect.New(dv.Type().Elem()).Elem()
		if err := assignValue(elem, src); err != nil {
			return nil // 可选字段不可解析 → nil，不连坐（response::optional）
		}
		dv.Set(elem.Addr()) // 修正 M0 decode.go:51 的漏 .Addr()
		return nil
	case reflect.Struct:
		return assignStruct(dv, src)
	case reflect.Slice:
		return assignSlice(dv, src)
	case reflect.Interface:
		dv.Set(reflect.ValueOf(src))
		return nil
	case reflect.String:
		s, _ := jsonutil.Text(src)
		dv.SetString(s)
		return nil
	case reflect.Bool:
		b, ok := jsonutil.Bool(src)
		if !ok {
			return fmt.Errorf("search: 无法解码布尔字段")
		}
		dv.SetBool(b)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u, ok := jsonutil.Unsigned(src)
		if !ok || dv.OverflowUint(u) {
			return fmt.Errorf("search: 无法解码无符号整数字段")
		}
		dv.SetUint(u)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, ok := jsonutil.Signed(src)
		if !ok || dv.OverflowInt(i) {
			return fmt.Errorf("search: 无法解码有符号整数字段")
		}
		dv.SetInt(i)
		return nil
	default:
		return fmt.Errorf("search: 不支持的解码目标 %s", dv.Kind())
	}
}

func assignNull(dv reflect.Value) error {
	switch dv.Kind() {
	case reflect.Pointer, reflect.Interface:
		dv.Set(reflect.Zero(dv.Type()))
	case reflect.Slice:
		dv.Set(reflect.MakeSlice(dv.Type(), 0, 0))
	case reflect.Struct:
		dv.Set(reflect.Zero(dv.Type()))
	case reflect.String:
		dv.SetString("")
	default:
		return fmt.Errorf("search: 必填标量为 null")
	}
	return nil
}

func assignStruct(dv reflect.Value, src any) error {
	obj, ok := src.(map[string]any)
	if !ok {
		return fmt.Errorf("search: 字段应为对象")
	}
	for _, f := range structFields(dv.Type()) {
		value, found := obj[f.name]
		if !found {
			// serde default：缺失键保持零值。
			continue
		}
		field := dv
		for _, i := range f.index {
			field = field.Field(i)
		}
		if err := assignValue(field, value); err != nil {
			// 可选字段（指针/字符串）已在 assignValue 内吞掉错误；其余严格失败。
			return err
		}
	}
	return nil
}

// fieldInfo/structFields 对齐 encoding/json 的匿名字段提升，表达
// search.rs 的 #[serde(flatten)]（wireFacts 嵌入 wireSong/wireLyric）。
type fieldInfo struct {
	index []int
	name  string
}

func structFields(t reflect.Type) []fieldInfo {
	var fields []fieldInfo
	var walk func(reflect.Type, []int)
	walk = func(cur reflect.Type, prefix []int) {
		for i := 0; i < cur.NumField(); i++ {
			field := cur.Field(i)
			// 匿名结构体字段即使类型未导出（wireFacts），其导出的成员仍可提升，
			// 对齐 encoding/json 的 #[serde(flatten)] 语义。
			if field.PkgPath != "" && !(field.Anonymous && field.Type.Kind() == reflect.Struct) {
				continue
			}
			tag := field.Tag.Get("json")
			name := tag
			for j := 0; j < len(tag); j++ {
				if tag[j] == ',' {
					name = tag[:j]
					break
				}
			}
			if name == "-" {
				continue
			}
			index := append(append([]int(nil), prefix...), i)
			if field.Anonymous && name == "" && field.Type.Kind() == reflect.Struct {
				walk(field.Type, index)
				continue
			}
			if name == "" {
				name = field.Name
			}
			fields = append(fields, fieldInfo{index: index, name: name})
		}
	}
	walk(t, nil)
	return fields
}

func assignSlice(dv reflect.Value, src any) error {
	if m, ok := src.(map[string]any); ok && len(m) == 0 {
		dv.Set(reflect.MakeSlice(dv.Type(), 0, 0))
		return nil
	}
	arr, ok := src.([]any)
	if !ok {
		return fmt.Errorf("search: 字段应为列表")
	}
	out := reflect.MakeSlice(dv.Type(), len(arr), len(arr))
	for i, e := range arr {
		if err := assignValue(out.Index(i), e); err != nil {
			return err
		}
	}
	dv.Set(out)
	return nil
}
