package jsonutil

import (
	"fmt"
	"math"
	"reflect"
	"strings"
)

// 通用响应信封。字段解码走严格标量通路（response.rs scalar）：
// status/error_code 缺失、null、布尔、对象或不可精确解码时整封信封失败；
// 键名区分 error_code 与 errcode 两种拼写（response.rs:14-43）。
// data 缺失或 null → 零值，不失败（response.rs:20-21 serde default）。

// Envelope 对齐 response.rs Envelope<T>（status/error_code/data）。
type Envelope[T any] struct {
	Status    uint32 `json:"status"`
	ErrorCode int64  `json:"error_code"`
	Data      T      `json:"data"`
}

// DefaultDataEnvelope 是 Envelope 的别名，保留上游"缺 data 即默认值"的命名。
type DefaultDataEnvelope[T any] = Envelope[T]

// ErrcodeEnvelope 对齐 response.rs ErrcodeEnvelope<T>（status/errcode/data）。
type ErrcodeEnvelope[T any] struct {
	Status  uint32 `json:"status"`
	Errcode int64  `json:"errcode"`
	Data    T      `json:"data"`
}

// AckEnvelope 对齐 response.rs AckEnvelope（无 data）。
type AckEnvelope struct {
	Status    uint32 `json:"status"`
	ErrorCode int64  `json:"error_code"`
}

func (e *Envelope[T]) decodeEnvelope(data []byte) error { return e.UnmarshalJSON(data) }

func (e *Envelope[T]) UnmarshalJSON(data []byte) error {
	root, err := Parse(data)
	if err != nil {
		return err
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return fmt.Errorf("jsonutil: 信封必须是 JSON 对象")
	}
	status, code, err := envelopeScalars(obj, "status", "error_code")
	if err != nil {
		return err
	}
	e.Status, e.ErrorCode = status, code
	if v, present := obj["data"]; present && v != nil {
		return assign(reflect.ValueOf(&e.Data).Elem(), v, true, "data")
	}
	var zero T
	e.Data = zero
	return nil
}

func (e *ErrcodeEnvelope[T]) decodeEnvelope(data []byte) error { return e.UnmarshalJSON(data) }

func (e *ErrcodeEnvelope[T]) UnmarshalJSON(data []byte) error {
	root, err := Parse(data)
	if err != nil {
		return err
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return fmt.Errorf("jsonutil: 信封必须是 JSON 对象")
	}
	status, code, err := envelopeScalars(obj, "status", "errcode")
	if err != nil {
		return err
	}
	e.Status, e.Errcode = status, code
	if v, present := obj["data"]; present && v != nil {
		return assign(reflect.ValueOf(&e.Data).Elem(), v, true, "data")
	}
	var zero T
	e.Data = zero
	return nil
}

func (e *AckEnvelope) decodeEnvelope(data []byte) error { return e.UnmarshalJSON(data) }

func (e *AckEnvelope) UnmarshalJSON(data []byte) error {
	root, err := Parse(data)
	if err != nil {
		return err
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return fmt.Errorf("jsonutil: 信封必须是 JSON 对象")
	}
	status, code, err := envelopeScalars(obj, "status", "error_code")
	if err != nil {
		return err
	}
	e.Status, e.ErrorCode = status, code
	return nil
}

// envelopeScalars 严格解码信封的两个标量字段（response.rs scalar）。
// 对齐 response_properties.rs 的断言：键缺失、null、"unknown"/布尔/对象
// 形态的 error_code 都必须失败，绝不变成成功确认。
func envelopeScalars(obj map[string]any, statusKey, codeKey string) (uint32, int64, error) {
	statusValue, ok := obj[statusKey]
	if !ok {
		return 0, 0, fmt.Errorf("jsonutil: 信封缺少 %s 字段", statusKey)
	}
	status, ok := Unsigned(statusValue)
	if !ok || status > math.MaxUint32 {
		return 0, 0, fmt.Errorf("jsonutil: 无法解码信封字段 %s", statusKey)
	}
	codeValue, ok := obj[codeKey]
	if !ok {
		return 0, 0, fmt.Errorf("jsonutil: 信封缺少 %s 字段", codeKey)
	}
	code, ok := Signed(codeValue)
	if !ok {
		return 0, 0, fmt.Errorf("jsonutil: 无法解码信封字段 %s", codeKey)
	}
	return uint32(status), code, nil
}

// DropConsumedKeys 从 raw（Parse 产出的 IR，map 可原地修改）中移除指定键，
// 可先用点号 path 下钻；缺失容器不产生任何改动，剩余键原样保留。
// 对齐 response.rs drop_consumed_keys（response.rs:279-296）。
func DropConsumedKeys(raw any, path string, keys ...string) {
	target := raw
	for _, segment := range strings.Split(path, ".") {
		if segment == "" {
			continue
		}
		obj, ok := target.(map[string]any)
		if !ok {
			return
		}
		next, ok := obj[segment]
		if !ok {
			return
		}
		target = next
	}
	obj, ok := target.(map[string]any)
	if !ok {
		return
	}
	for _, key := range keys {
		delete(obj, key)
	}
}
