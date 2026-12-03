package jsonutil

import (
	"encoding/json"
	"math"
	"testing"
)

// 防的回归：解析器接受 JSON 值之后的尾随内容（serde_json::from_slice 会拒绝）。
func TestParseRejectsTrailingData(t *testing.T) {
	if _, err := Parse([]byte(`{"a":1} trailing`)); err == nil {
		t.Fatal("尾随数据应报错")
	}
	v, err := Parse([]byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := v.(map[string]any); !ok {
		t.Fatalf("IR=%T", v)
	}
}

// 防的回归：精确无符号解码经 float64 丢精度，或把负号/非整数/溢出当成功。
func TestExactUnsignedBoundaries(t *testing.T) {
	cases := []struct {
		in   string
		want uint64
		ok   bool
	}{
		{"0", 0, true},
		{"18446744073709551615", math.MaxUint64, true},
		{"18446744073709551616", 0, false},
		{"-1", 0, false},
		{"1.0", 1, true},
		{"1.5", 0, false},
		{"1e3", 1000, true},
		{"1.5e3", 1500, true},
		{"1e-1", 0, false},
		{"2.8162962909184e+14", 281629629091840, true},
		{"", 0, false},
	}
	for _, c := range cases {
		got, ok := ExactUnsigned(json.Number(c.in))
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("ExactUnsigned(%q)=(%d,%v)，期望 (%d,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

// 防的回归：Unsigned 不接受数字字符串的前导 +/空白，或把带指数的字符串当失败。
func TestUnsignedAcceptsNumericStrings(t *testing.T) {
	cases := []struct {
		in   any
		want uint64
		ok   bool
	}{
		{json.Number("42"), 42, true},
		{uint64(42), 42, true},
		{uint32(42), 42, true},
		{uint(42), 42, true},
		{42, 42, true},
		{-1, 0, false},
		{"+123", 123, true},
		{" 123 ", 123, true},
		{"1.8446744073709551615e19", math.MaxUint64, true},
		{"abc", 0, false},
		{nil, 0, false},
	}
	for _, c := range cases {
		got, ok := Unsigned(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("Unsigned(%#v)=(%d,%v)，期望 (%d,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

// 防的回归：Signed 不接受 i64 最小值，或把超出 i64 的负数静默截断。
func TestSignedBoundaries(t *testing.T) {
	cases := []struct {
		in   any
		want int64
		ok   bool
	}{
		{json.Number("-9223372036854775808"), math.MinInt64, true},
		{json.Number("9223372036854775807"), math.MaxInt64, true},
		{json.Number("9223372036854775808"), 0, false},
		{json.Number("-9223372036854775809"), 0, false},
		{"-1", -1, true},
		{"1", 1, true},
		{"-abc", 0, false},
		{nil, 0, false},
	}
	for _, c := range cases {
		got, ok := Signed(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("Signed(%#v)=(%d,%v)，期望 (%d,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

// 防的回归：Float 接受 Inf/NaN，或把非法字符串当 0。
func TestFloatRejectsNonFinite(t *testing.T) {
	cases := []struct {
		in   any
		want float64
		ok   bool
	}{
		{json.Number("1.5"), 1.5, true},
		{" 2.5 ", 2.5, true},
		{"NaN", 0, false},
		{"Inf", 0, false},
		{json.Number("1e400"), 0, false},
		{"abc", 0, false},
	}
	for _, c := range cases {
		got, ok := Float(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("Float(%#v)=(%v,%v)，期望 (%v,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

// 防的回归：Bool 把 "TRUE"/2 当布尔，或数字字符串 0/1 不被接受。
func TestBoolProtocolForms(t *testing.T) {
	cases := []struct {
		in   any
		want bool
		ok   bool
	}{
		{true, true, true},
		{false, false, true},
		{"true", true, true},
		{"false", false, true},
		{"TRUE", false, false},
		{json.Number("1"), true, true},
		{json.Number("0"), false, true},
		{json.Number("2"), false, false},
		{2, false, false},
	}
	for _, c := range cases {
		got, ok := Bool(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("Bool(%#v)=(%v,%v)，期望 (%v,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

// 防的回归：Text 把数字 id 经 float64 变成科学计数法，或对象/数组不该落文本。
func TestTextKeepsExactNumberSpelling(t *testing.T) {
	cases := []struct {
		in   any
		want string
		ok   bool
	}{
		{"00123", "00123", true},
		{json.Number("2.8162962909184e+14"), "281629629091840", true},
		{json.Number("1.5"), "1.5", true},
		{uint64(42), "42", true},
		{int64(-7), "-7", true},
		{float64(1.5), "1.5", true},
		{map[string]any{}, "", false},
		{nil, "", false},
	}
	for _, c := range cases {
		got, ok := Text(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("Text(%#v)=(%q,%v)，期望 (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}
