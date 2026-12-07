package jsonutil

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

// overflowError 标记数值越界：这是硬错误，不因可选字段被吞成 nil。
type overflowError struct{ path string }

func (e *overflowError) Error() string {
	return fmt.Sprintf("jsonutil: 数值越界 %s", emptyPath(e.path))
}

func overflowAt(path string) error { return &overflowError{path: path} }

// Decode 将 JSON 字节解码进 v（必须是非 nil 指针），遵守包文档所述的共享
// 解码纪律。等价于上游 response.rs 的 from_value(Value::deserialize(...)) 通路。
func Decode(data []byte, v any) error {
	// 通用信封必须用自带的严格校验（status/error_code 拼写、缺键、非对象），
	// 不能只靠反射填充。用专门的标记接口避免与其他 UnmarshalJSON 实现
	//（如 domain DTO 回调 jsonutil.Decode）互相递归。
	if envelope, ok := v.(interface{ decodeEnvelope([]byte) error }); ok {
		return envelope.decodeEnvelope(data)
	}
	root, err := Parse(data)
	if err != nil {
		return err
	}
	return FromValue(root, v)
}

// FromValue 将 IR 值解码进 v（必须是非 nil 指针）。对齐 response.rs from_value。
func FromValue(src any, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("jsonutil: Decode 目标必须是非 nil 指针，得到 %T", v)
	}
	// 根节点类型由调用方保证，strict 控制的是「类型不符是否报错」；
	// 根结构体的字段宽容性由 fieldStrict 决定，故顶层传 false。
	return assign(rv.Elem(), src, false, "")
}

// assign 把 src（IR 值）填入 dv。
//
// strict 仅约束当前节点：失败时 strict=true 返回错误，strict=false 留零值并
// 吞掉错误。子节点的宽容性由其自身的种类与位置决定（结构体指针字段一律宽容，
// 对应上游 response::optional；slice/map 元素严格，对应 list/Vec 语义）。
func assign(dv reflect.Value, src any, strict bool, path string) error {
	if dv.Type() == rawMessageType {
		return assignRawMessage(dv, src, strict, path)
	}
	if src == nil {
		return assignNull(dv, strict, path)
	}
	switch dv.Kind() {
	case reflect.Pointer:
		elem := reflect.New(dv.Type().Elem()).Elem()
		if err := assign(elem, src, true, path); err != nil {
			// 数值溢出/越界是硬错误，绝不因可选字段被吞成 nil
			//（response_properties.rs:28-31 overflow_is_an_error）。
			var overflow *overflowError
			if errors.As(err, &overflow) {
				return err
			}
			if strict {
				return err
			}
			// 其余不可解析的可选字段 → 保持 nil，不连坐（response.rs optional）。
			return nil
		}
		dv.Set(elem.Addr())
		return nil
	case reflect.Struct:
		return assignStruct(dv, src, strict, path)
	case reflect.Slice:
		return assignSlice(dv, src, strict, path)
	case reflect.Map:
		return assignMap(dv, src, strict, path)
	case reflect.Interface:
		dv.Set(reflect.ValueOf(src))
		return nil
	case reflect.String:
		// 文本语义：数字 → 精确十进制文本（response.rs text()）。
		// 严格位置（如列表元素）拒绝对象/数组等非文本形态；宽松位置
		// （display-only text 字段）用 unwrap_or_default 得到空串。
		s, ok := Text(src)
		if !ok && strict {
			return fail(dv, src, strict, path)
		}
		dv.SetString(s)
		return nil
	case reflect.Bool:
		b, ok := Bool(src)
		if !ok {
			return fail(dv, src, strict, path)
		}
		dv.SetBool(b)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u, ok := Unsigned(src)
		if !ok {
			// 纯十进制正整数但超出 uint64：这是"值越界"，不是"类型不符"，
			// 即使字段是 optional 也必须硬失败（response_properties overflow）。
			if integerLiteralOutOfRange(src, false) {
				return overflowAt(path)
			}
			return fail(dv, src, strict, path)
		}
		if dv.OverflowUint(u) {
			return overflowAt(path)
		}
		dv.SetUint(u)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, ok := Signed(src)
		if !ok {
			if integerLiteralOutOfRange(src, true) {
				return overflowAt(path)
			}
			return fail(dv, src, strict, path)
		}
		if dv.OverflowInt(i) {
			return overflowAt(path)
		}
		dv.SetInt(i)
		return nil
	case reflect.Float32, reflect.Float64:
		f, ok := Float(src)
		if !ok {
			return fail(dv, src, strict, path)
		}
		if dv.OverflowFloat(f) {
			return overflowAt(path)
		}
		dv.SetFloat(f)
		return nil
	default:
		return fail(dv, src, strict, path)
	}
}

// integerLiteralOutOfRange 判定 src 是否为"纯十进制整数 token，但超出
// 目标无符号/有符号 64 位范围"。浮点/科学计数/非数字 token 不算越界，
// 仍按普通的类型不符处理（optional 字段保持 nil）。
func integerLiteralOutOfRange(src any, signed bool) bool {
	number, ok := src.(json.Number)
	if !ok {
		return false
	}
	text := number.String()
	if text == "" || strings.ContainsAny(text, ".eE") {
		return false
	}
	if signed {
		_, err := strconv.ParseInt(text, 10, 64)
		return err != nil
	}
	if strings.HasPrefix(text, "-") {
		return false
	}
	_, err := strconv.ParseUint(strings.TrimPrefix(text, "+"), 10, 64)
	return err != nil
}

// assignNull 处理 null / 缺失：指针、map、interface → 零值；slice → 空 slice
// （response.rs list 的 null 语义）；struct → 零值（契约 §5「null 宽容」）；
// 字符串 → 空串（text 语义）；strict 标量视为失败。
func assignNull(dv reflect.Value, strict bool, path string) error {
	switch dv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Interface:
		dv.Set(reflect.Zero(dv.Type()))
		return nil
	case reflect.Slice:
		dv.Set(reflect.MakeSlice(dv.Type(), 0, 0))
		return nil
	case reflect.Struct:
		dv.Set(reflect.Zero(dv.Type()))
		return nil
	case reflect.String:
		dv.SetString("")
		return nil
	default:
		return fail(dv, nil, strict, path)
	}
}

func assignRawMessage(dv reflect.Value, src any, strict bool, path string) error {
	if src == nil {
		dv.Set(reflect.Zero(dv.Type()))
		return nil
	}
	b, err := json.Marshal(src) // json.Number 按原始 token 输出，不损失精度
	if err != nil {
		return fail(dv, src, strict, path)
	}
	dv.SetBytes(b)
	return nil
}

func assignStruct(dv reflect.Value, src any, strict bool, path string) error {
	obj, ok := src.(map[string]any)
	if !ok {
		return fail(dv, src, strict, path)
	}
	for _, f := range structFields(dv.Type()) {
		value, found := lookupKey(obj, f.name)
		if !found {
			continue // serde default：缺失键保持零值
		}
		field := dv
		for _, i := range f.index {
			field = field.Field(i)
		}
		// 字段宽容度：指针字段（上游 Option<T> + response::optional）永远宽容，
		// 即使在严格容器里也不能把坏值升级成整条失败——上游 from_value 对
		// Vec 元素仍逐字段走 deserialize_with。其余字段在严格容器（列表元素）
		// 里收紧，防止必填标量/字符串被静默吞成零值。
		fieldStrictness := fieldStrict(field)
		if strict && field.Kind() != reflect.Pointer {
			fieldStrictness = true
		}
		if err := assign(field, value, fieldStrictness, joinPath(path, f.name)); err != nil {
			return err
		}
	}
	return nil
}

// fieldStrict 决定结构体字段位置的宽容性：
//   - 指针字段（Rust Option<T> + response::optional）宽容：不可解析 → nil；
//   - 字符串字段（response::text）宽容：不可解析 → 空串；
//   - 其余（必填标量、slice、map、struct、RawMessage、interface）严格。
func fieldStrict(fv reflect.Value) bool {
	switch fv.Kind() {
	case reflect.Pointer, reflect.String, reflect.Interface:
		return false
	}
	if fv.Type() == rawMessageType {
		return false
	}
	return true
}

func assignSlice(dv reflect.Value, src any, strict bool, path string) error {
	if m, ok := src.(map[string]any); ok && len(m) == 0 {
		// 上游把空集合也序列化成 {}（response.rs:81-86），归一为空 slice。
		dv.Set(reflect.MakeSlice(dv.Type(), 0, 0))
		return nil
	}
	arr, ok := src.([]any)
	if !ok {
		return fail(dv, src, strict, path)
	}
	out := reflect.MakeSlice(dv.Type(), len(arr), len(arr))
	for i, e := range arr {
		if err := assign(out.Index(i), e, true, fmt.Sprintf("%s[%d]", path, i)); err != nil {
			return err
		}
	}
	dv.Set(out)
	return nil
}

func assignMap(dv reflect.Value, src any, strict bool, path string) error {
	obj, ok := src.(map[string]any)
	if !ok {
		return fail(dv, src, strict, path)
	}
	out := reflect.MakeMapWithSize(dv.Type(), len(obj))
	valueType := dv.Type().Elem()
	for key, e := range obj {
		entry := reflect.New(valueType).Elem()
		keyPath := joinPath(path, key)
		if valueType.Kind() == reflect.Pointer {
			// map 值为 Option：单条坏值 → nil 条目，其余保留
			// （response.rs optional_map 的 per-entry .ok()）。
			_ = assign(entry, e, false, keyPath)
			out.SetMapIndex(reflect.ValueOf(key).Convert(dv.Type().Key()), entry)
			continue
		}
		if err := assign(entry, e, true, keyPath); err != nil {
			continue // 非指针值：跳过坏条目，保留其余
		}
		out.SetMapIndex(reflect.ValueOf(key).Convert(dv.Type().Key()), entry)
	}
	dv.Set(out)
	return nil
}

func fail(dv reflect.Value, src any, strict bool, path string) error {
	if !strict {
		dv.Set(reflect.Zero(dv.Type()))
		return nil
	}
	return fmt.Errorf("jsonutil: 无法解码接口响应字段 %s（%s 值无法按 %s 解码）",
		emptyPath(path), jsonKind(src), dv.Type())
}

func emptyPath(path string) string {
	if path == "" {
		return "*"
	}
	return path
}

// jsonKind 只暴露 IR 的种类标签，绝不携带值本身——错误信息里不能出现
// 响应内容（error.rs:39 纪律的延伸）。
func jsonKind(src any) string {
	switch src.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case json.Number:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return "unknown"
	}
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func lookupKey(obj map[string]any, name string) (any, bool) {
	if v, ok := obj[name]; ok {
		return v, true
	}
	for k, v := range obj {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return nil, false
}

var rawMessageType = reflect.TypeOf(json.RawMessage(nil))

type fieldInfo struct {
	index []int
	name  string
}

// structFieldCache 按 reflect.Type 缓存 structFields 的结果。字段映射只取决于
// 类型本身（标签、匿名提升、导出性都是编译期固定的），所以可以安全地在多个
// goroutine 间共享同一份只读切片，避免每解码一个结构体值就重新反射遍历一遍。
var structFieldCache sync.Map // reflect.Type -> []fieldInfo

// structFields 汇总 JSON 键 → 字段的映射；无标签的匿名结构体字段按
// encoding/json 的提升规则展开，对应 Rust 的 #[serde(flatten)]。
//
// 同一个类型只反射构造一次，之后返回共享的只读切片。调用方（assignStruct）
// 只遍历读取，不得 append 或改写返回切片/元素——它是缓存本身，不是调用方的
// 私有数据。
func structFields(t reflect.Type) []fieldInfo {
	if cached, ok := structFieldCache.Load(t); ok {
		return cached.([]fieldInfo)
	}
	fields := buildStructFields(t)
	actual, _ := structFieldCache.LoadOrStore(t, fields)
	return actual.([]fieldInfo)
}

func buildStructFields(t reflect.Type) []fieldInfo {
	var fields []fieldInfo
	var walk func(t reflect.Type, prefix []int)
	walk = func(t reflect.Type, prefix []int) {
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" {
				continue // 未导出字段
			}
			tag, ok := f.Tag.Lookup("json")
			if ok && strings.Split(tag, ",")[0] == "-" {
				continue
			}
			name := strings.Split(tag, ",")[0]
			index := append(append([]int(nil), prefix...), i)
			if f.Anonymous && name == "" && f.Type.Kind() == reflect.Struct {
				walk(f.Type, index)
				continue
			}
			if name == "" {
				name = f.Name
			}
			fields = append(fields, fieldInfo{index: index, name: name})
		}
	}
	walk(t, nil)
	return fields
}
