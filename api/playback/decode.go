package playback

import (
	"fmt"
	"reflect"

	"probe/domain/jsonutil"
)

// decodeFrom 把 jsonutil.Parse 产出的 IR 值填入目标结构体。
// 与 search 线同理：domain/jsonutil/decode.go:51 的指针字段赋值漏 .Addr()
// 会 panic（M0 未修复），本线不得改 domain/，故在本地修正；标量转换仍完全
// 复用 M0 的 jsonutil.Parse/Unsigned/Signed/Text/Float 助手（契约 §5）。
func decodeFrom(src any, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("playback: 解码目标必须是非 nil 指针")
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
			return nil // 可选字段宽容：不可解析 → nil
		}
		dv.Set(elem.Addr()) // 修正 M0 decode.go:51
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
			return fmt.Errorf("playback: 无法解码布尔字段")
		}
		dv.SetBool(b)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u, ok := jsonutil.Unsigned(src)
		if !ok || dv.OverflowUint(u) {
			return fmt.Errorf("playback: 无法解码无符号整数字段")
		}
		dv.SetUint(u)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, ok := jsonutil.Signed(src)
		if !ok || dv.OverflowInt(i) {
			return fmt.Errorf("playback: 无法解码有符号整数字段")
		}
		dv.SetInt(i)
		return nil
	case reflect.Float32, reflect.Float64:
		f, ok := jsonutil.Float(src)
		if !ok || dv.OverflowFloat(f) {
			return fmt.Errorf("playback: 无法解码浮点字段")
		}
		dv.SetFloat(f)
		return nil
	default:
		return fmt.Errorf("playback: 不支持的解码目标 %s", dv.Kind())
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
		return fmt.Errorf("playback: 必填标量为 null")
	}
	return nil
}

func assignStruct(dv reflect.Value, src any) error {
	obj, ok := src.(map[string]any)
	if !ok {
		return fmt.Errorf("playback: 字段应为对象")
	}
	t := dv.Type()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.PkgPath != "" {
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
		if name == "" || name == "-" {
			name = field.Name
		}
		value, found := obj[name]
		if !found {
			continue
		}
		if err := assignValue(dv.Field(i), value); err != nil {
			return err
		}
	}
	return nil
}

func assignSlice(dv reflect.Value, src any) error {
	if m, ok := src.(map[string]any); ok && len(m) == 0 {
		dv.Set(reflect.MakeSlice(dv.Type(), 0, 0))
		return nil
	}
	arr, ok := src.([]any)
	if !ok {
		return fmt.Errorf("playback: 字段应为列表")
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
