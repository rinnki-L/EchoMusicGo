package videokit

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// errNotList 只用于内部判定，不进入 ApiError 文本。
var errNotList = errors.New("jsonutil: 视频响应字段应为列表")

// DecodeEnvelope 对齐上游 `#[serde(default, deserialize_with=scalar)] error_code`
// 的信封语义（video_detail.rs:11-18 / video_privilege.rs:11-18 /
// kmr_audio_mv.rs:11-18 / mv_collect.rs:11-16）：
//   - status 缺失/null/不可精确解码 → 失败（scalar，无 default）；
//   - error_code 缺失 → 0（serde default）；present null/不可解码 → 失败；
//   - data 缺失/null → nil（不失败）。
//
// 返回原始 IR 的 data 节点，交给各端点按自身形状继续解码。
func DecodeEnvelope(raw []byte) (status uint32, code int64, data any, apiErr *apierr.ApiError) {
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return 0, 0, nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return 0, 0, nil, apierr.Decode()
	}
	statusValue, present := obj["status"]
	if !present {
		return 0, 0, nil, apierr.Decode()
	}
	parsedStatus, ok := jsonutil.Unsigned(statusValue)
	if !ok || parsedStatus > math.MaxUint32 {
		return 0, 0, nil, apierr.Decode()
	}
	status = uint32(parsedStatus)

	if codeValue, present := obj["error_code"]; present {
		if codeValue == nil {
			return 0, 0, nil, apierr.Decode()
		}
		parsed, ok := jsonutil.Signed(codeValue)
		if !ok {
			return 0, 0, nil, apierr.Decode()
		}
		code = parsed
	}
	data = obj["data"]
	return status, code, data, nil
}

// ObjectResolutions 对齐 response::object::<Resolutions>：解码失败 → 零值，
// 绝不失败（response.rs:105-109）。用于 kmr_audio_mv 的 h264/h265/mkv 嵌套对象。
func ObjectResolutions(v any) Resolutions {
	var r Resolutions
	if v == nil {
		return r
	}
	if _, ok := v.(map[string]any); !ok {
		return r
	}
	if err := jsonutil.FromValue(v, &r); err != nil {
		return Resolutions{}
	}
	FillExtension(v, &r)
	return r
}

// ArtistsFromList 对齐 response::list::<Author>：null/{} → 空；数组元素必须
// 是对象，否则整行失败（Vec 元素严格）。逐个转成 Artist 并保留扩展键。
func ArtistsFromList(v any) ([]Artist, error) {
	arr, empty, err := asObjectList(v)
	if err != nil {
		return nil, err
	}
	out := make([]Artist, 0, len(arr))
	if empty {
		return out, nil
	}
	for _, element := range arr {
		var a Author
		if err := jsonutil.FromValue(element, &a); err != nil {
			return nil, err
		}
		out = append(out, ArtistFrom(a, element))
	}
	return out, nil
}

// TagsFromList 对齐 response::list::<Tag>：语义同 ArtistsFromList。
func TagsFromList(v any) ([]Tag, error) {
	arr, empty, err := asObjectList(v)
	if err != nil {
		return nil, err
	}
	out := make([]Tag, 0, len(arr))
	if empty {
		return out, nil
	}
	for _, element := range arr {
		var t WireTag
		if err := jsonutil.FromValue(element, &t); err != nil {
			return nil, err
		}
		tag := Tag{TagID: t.TagID, TagName: t.TagName}
		FillExtension(element, &tag)
		out = append(out, tag)
	}
	return out, nil
}

// asObjectList 归一 response::list 的容器形态：null/空对象 → 空列表；
// 非数组 → 错误；返回元素对象切片（元素非对象时返回错误）。
func asObjectList(v any) ([]map[string]any, bool, error) {
	if v == nil {
		return nil, true, nil
	}
	if m, ok := v.(map[string]any); ok && len(m) == 0 {
		return nil, true, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, false, errNotList
	}
	out := make([]map[string]any, len(arr))
	for i, element := range arr {
		obj, ok := element.(map[string]any)
		if !ok {
			return nil, false, errNotList
		}
		out[i] = obj
	}
	return out, false, nil
}

// FillExtension 把 IR 对象中未被 wire 结构体 json tag 覆盖的键收进目标结构体的
// Extension 字段（对齐上游 #[serde(flatten)] extension）。target 必须是指针。
// 匿名内嵌结构体（用于压平 h264 等 Resolutions）的字段名也算“已知键”。
func FillExtension(source any, target any) {
	obj, ok := source.(map[string]any)
	if !ok || obj == nil {
		return
	}
	rv := reflect.ValueOf(target)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return
	}
	f := rv.Elem().FieldByName("Extension")
	if !f.IsValid() || !f.CanSet() {
		return
	}
	known := map[string]bool{}
	collectKnownJSONNames(rv.Elem().Type(), known)
	ext := map[string]json.RawMessage{}
	for k, value := range obj {
		if known[k] || strings.EqualFold(k, "extension") {
			continue
		}
		b, err := json.Marshal(value)
		if err != nil {
			continue
		}
		ext[k] = b
	}
	f.Set(reflect.ValueOf(ext))
}

// collectKnownJSONNames 递归收集结构体的已知 JSON 键名：匿名内嵌结构体
// （无 json 名）按 encoding/json 的提升规则展开（对应 serde flatten）。
func collectKnownJSONNames(t reflect.Type, known map[string]bool) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		tag := f.Tag.Get("json")
		name := strings.Split(tag, ",")[0]
		if name == "-" {
			continue
		}
		if f.Anonymous && name == "" && f.Type.Kind() == reflect.Struct {
			collectKnownJSONNames(f.Type, known)
			continue
		}
		if name == "" {
			name = f.Name
		}
		known[name] = true
	}
}
