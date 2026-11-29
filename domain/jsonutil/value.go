// Package jsonutil 实现所有端点共享的 JSON 解码纪律，对齐上游
// EchoMusicNext crates/echo-api/src/util/response.rs 与 util/numeric.rs：
//
//   - 数字一律精确解码，绝不经过 float64（json.Number 保留原始 token）；
//   - 数值字符串（含 "+00123"、科学计数法 "2.8162962909184e+14"）按精确值解出；
//   - 文本 id 保留原始拼写（数字 123 → "123"，字符串 "00123" 原样保留）；
//   - null / 不可解析的可选字段 → 零值或 nil，不连坐整行失败；
//   - 列表字段 null / {} → 空 slice；metadata map 单条坏值不丢弃其余条目。
//
// 其他线（M1/M2/M3）直接使用本包的标量助手与 Decode/FromValue，不得各写一套。
package jsonutil

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
)

// Parse 将 JSON 字节解析为中间表示（IR）：对象 → map[string]any，
// 数组 → []any，数字 → json.Number（保留原始 token），其余 string/bool/nil。
// 对齐 serde_json::Value + arbitrary_precision（response.rs 的输入形态）。
func Parse(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	// serde_json::from_slice 拒绝值之后的尾随内容。
	if dec.More() {
		return nil, errors.New("json: 值之后存在尾随数据")
	}
	return v, nil
}

// ExactUnsigned 将 JSON 数字 token 精确解码为 u64。
// 逐行对齐 numeric.rs exact_unsigned（numeric.rs:21-55）：支持十进制与
// 科学计数法 token，拒绝负数、非整数值与溢出，绝不经过 float64。
func ExactUnsigned(n json.Number) (uint64, bool) {
	token := n.String()
	if token == "" {
		return 0, false
	}
	if v, err := strconv.ParseUint(token, 10, 64); err == nil {
		return v, true
	}
	if strings.HasPrefix(token, "-") {
		return 0, false
	}
	var mantissa string
	var exponent int64
	if i := strings.IndexAny(token, "eE"); i >= 0 {
		e, ok := parseExponent(token[i+1:])
		if !ok {
			return 0, false
		}
		mantissa, exponent = token[:i], e
	} else {
		mantissa, exponent = token, 0
	}
	var fraction int64
	if j := strings.IndexByte(mantissa, '.'); j >= 0 {
		fraction = int64(len(mantissa) - j - 1)
	}
	digits := strings.ReplaceAll(mantissa, ".", "")
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return 0, true
	}
	scale := exponent - fraction
	var zeros uint64
	if scale < 0 {
		remove := uint64(-scale)
		if remove > uint64(len(digits)) {
			return 0, false
		}
		for _, c := range digits[uint64(len(digits))-remove:] {
			if c != '0' {
				return 0, false
			}
		}
		digits = digits[:uint64(len(digits))-remove]
	} else {
		zeros = uint64(scale)
	}
	if uint64(len(digits))+zeros > 20 {
		return 0, false
	}
	value, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return 0, false
	}
	pow := uint64(1)
	for i := uint64(0); i < zeros; i++ {
		if pow > math.MaxUint64/10 {
			return 0, false
		}
		pow *= 10
	}
	if value > math.MaxUint64/pow {
		return 0, false
	}
	return value * pow, true
}

// parseExponent 解析科学计数法的指数部分（Rust e.parse::<i32>()，接受 +/-）。
func parseExponent(exponent string) (int64, bool) {
	e, err := strconv.ParseInt(exponent, 10, 32)
	if err != nil {
		return 0, false
	}
	return e, true
}

// Unsigned 将 IR 值精确解码为 u64：JSON 数字或数字字符串。
// 对齐 response.rs unsigned（response.rs:115-126）：字符串先 trim，
// 接受前导 '+'（Rust u64::from_str 语义），失败时再按 JSON 数字 token
// 走精确解码（覆盖 "1.8446744073709551615e19" 等指数字符串）。
func Unsigned(v any) (uint64, bool) {
	switch t := v.(type) {
	case json.Number:
		return ExactUnsigned(t)
	case uint64:
		return t, true
	case uint32:
		return uint64(t), true
	case uint:
		return uint64(t), true
	case int:
		if t < 0 {
			return 0, false
		}
		return uint64(t), true
	case string:
		trimmed := strings.TrimSpace(t)
		if u, err := strconv.ParseUint(strings.TrimPrefix(trimmed, "+"), 10, 64); err == nil {
			return u, true
		}
		var n json.Number
		if err := json.Unmarshal([]byte(trimmed), &n); err == nil {
			return ExactUnsigned(n)
		}
	}
	return 0, false
}

// Signed 将 IR 值精确解码为 i64。对齐 response.rs signed（response.rs:127-143）：
// 先走无符号通路，再处理负数；"-9223372036854775808" → i64 最小值。
func Signed(v any) (int64, bool) {
	if u, ok := Unsigned(v); ok {
		if u > math.MaxInt64 {
			return 0, false
		}
		return int64(u), true
	}
	var text string
	switch t := v.(type) {
	case json.Number:
		text = t.String()
	case string:
		text = strings.TrimSpace(t)
	default:
		return 0, false
	}
	magnitude, ok := strings.CutPrefix(text, "-")
	if !ok {
		return 0, false
	}
	m, ok := Unsigned(magnitude)
	if !ok {
		return 0, false
	}
	switch {
	case m == 1<<63:
		return math.MinInt64, true
	case m > math.MaxInt64:
		return 0, false
	default:
		return -int64(m), true
	}
}

// Float 将 IR 值解码为 f64（数字或字符串，必须有限）。
// 对齐 response.rs deserialize_f64（response.rs:175-184）。
func Float(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64() // 溢出时返回 ±Inf，由下面的有限性检查拒绝
		if err == nil && isFinite(f) {
			return f, true
		}
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err == nil && isFinite(f) {
			return f, true
		}
	}
	return 0, false
}

// Bool 解码布尔：true/"true"/"false"/0/1。对齐 response.rs deserialize_bool
// （response.rs:188-198）：字符串先按字面量匹配，再走无符号数值 0/1。
func Bool(v any) (bool, bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		if t == "true" {
			return true, true
		}
		if t == "false" {
			return false, true
		}
	case json.Number:
	}
	if u, ok := Unsigned(v); ok {
		switch u {
		case 0:
			return false, true
		case 1:
			return true, true
		}
	}
	return false, false
}

// Text 解码展示用文本：字符串原样保留；数字按精确值转十进制文本
// （非整数 token 原样保留）。对齐 response.rs deserialize_string
// （response.rs:199-209）与 text() 的 unwrap_or_default 语义：
// null / 对象 / 数组等不可解码形态 → 空字符串，绝不失败。
func Text(v any) (string, bool) {
	switch t := v.(type) {
	case string:
		return t, true
	case json.Number:
		if u, ok := ExactUnsigned(t); ok {
			return strconv.FormatUint(u, 10), true
		}
		return t.String(), true
	case uint64:
		return strconv.FormatUint(t, 10), true
	case uint32:
		return strconv.FormatUint(uint64(t), 10), true
	case uint:
		return strconv.FormatUint(uint64(t), 10), true
	case int:
		return strconv.FormatInt(int64(t), 10), true
	case int64:
		return strconv.FormatInt(t, 10), true
	case float64:
		if isFinite(t) {
			return strconv.FormatFloat(t, 'f', -1, 64), true
		}
	}
	return "", false
}

func isFinite(f float64) bool {
	return !math.IsInf(f, 0) && !math.IsNaN(f)
}
