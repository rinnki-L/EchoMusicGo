package apiutil

import (
	"encoding/json"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Challenge 对齐 verification.rs:12-34：从响应体与 ssa-code header 提取传输层
// 挑战元数据。只有「errcode==20028 或 status==0」且拿到实际事件 id 时才成立；
// 业务码本身不构成挑战证据。
//
// 事件 id 优先级：body.ssaCode → ssa-code header → body.data.event_id。
// header 传空字符串等价于未提供（Rust filter(|v| !v.is_empty())）。
func Challenge(header string, bytes []byte) *apierr.Challenge {
	body, err := jsonutil.Parse(bytes)
	if err != nil {
		// serde_json::from_slice(...).unwrap_or_default() → Value::Null。
		body = nil
	}
	obj, _ := body.(map[string]any)

	var candidate string
	switch {
	case truthy(member(obj, "ssaCode")):
		candidate = coerceString(member(obj, "ssaCode"))
	case header != "":
		candidate = header
	case truthy(nestedMember(obj, "data", "event_id")):
		candidate = coerceString(nestedMember(obj, "data", "event_id"))
	default:
		return nil
	}

	eventID := strings.TrimSpace(candidate)
	if eventID == "" {
		return nil
	}
	if coerceNumber(member(obj, "error_code")) != 20028 &&
		coerceNumber(member(obj, "status")) != 0 {
		return nil
	}
	return &apierr.Challenge{EventID: eventID}
}

// member 读取 JSON 对象成员；obj 不是对象或键缺失时返回 nil（Rust Value 索引
// 对非对象一律返回 Null）。
func member(obj map[string]any, key string) any {
	if obj == nil {
		return nil
	}
	return obj[key]
}

// nestedMember 读取 body["data"]["event_id"]：data 不是对象时等价于 Null。
func nestedMember(obj map[string]any, outer, inner string) any {
	data, _ := member(obj, outer).(map[string]any)
	return member(data, inner)
}

// truthy 对齐 verification.rs:38-46 的 JSON truthiness：
// Null=false，Bool 取自身，Number 非 0 为真，String 非空为真，Array/Object 恒真。
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case json.Number:
		f, err := strconv.ParseFloat(t.String(), 64)
		return err == nil && f != 0
	case string:
		return t != ""
	case []any, map[string]any:
		return true
	}
	return false
}

// coerceString 对齐 verification.rs:47-64 的 string()：数组用逗号连接（null 元素
// 转空串），对象 → "[object Object]"，其余按 JSON 文本输出。
func coerceString(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			if item == nil {
				parts = append(parts, "")
			} else {
				parts = append(parts, coerceString(item))
			}
		}
		return strings.Join(parts, ",")
	case map[string]any:
		return "[object Object]"
	case bool:
		return strconv.FormatBool(t)
	case json.Number:
		return t.String()
	default:
		return ""
	}
}

// coerceNumber 对齐 verification.rs:65-90 的 number()：
// Null / 缺失字段 → 0；Bool → 0/1；Number → f64；Object → NaN（不等任何阈值）；
// 字符串先 trim，空串 → 0，支持 0x/0o/0b 前缀（大小写不敏感），否则按十进制解析。
func coerceNumber(v any) float64 {
	switch t := v.(type) {
	case nil:
		return 0
	case bool:
		if t {
			return 1
		}
		return 0
	case json.Number:
		f, _ := strconv.ParseFloat(t.String(), 64)
		return f
	case map[string]any:
		return nanValue()
	case string:
		text := strings.TrimSpace(t)
		if text == "" {
			return 0
		}
		for _, spec := range []struct {
			prefix string
			base   int
		}{
			{"0x", 16}, {"0o", 8}, {"0b", 2},
		} {
			if len(text) >= 2 && strings.EqualFold(text[:2], spec.prefix) {
				u, err := strconv.ParseUint(text[2:], spec.base, 64)
				if err != nil {
					return nanValue()
				}
				return float64(u)
			}
		}
		f, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nanValue()
		}
		return f
	default:
		return nanValue()
	}
}

func nanValue() float64 {
	var zero float64
	return zero / zero
}
