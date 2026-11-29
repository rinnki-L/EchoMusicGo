package jsonutil

import (
	"encoding/json"
	"math"
	"testing"
)

// 数值精确性向量逐项对齐 numeric.rs:66-91 的测试。
func TestExactUnsignedTokens(t *testing.T) {
	accept := []struct {
		token    string
		expected uint64
	}{
		{"2.8162962909184e+14", 281629629091840},
		{"5.6298461514957e+14", 562984615149570},
		{"0.000e20", 0},
		{"1.8446744073709551615e19", math.MaxUint64},
		{"18446744073709551615", math.MaxUint64},
		{"123", 123},
		{"123.0", 123},
		{"10.0", 10},
		{"0", 0},
	}
	for _, tt := range accept {
		if got, ok := ExactUnsigned(json.Number(tt.token)); !ok || got != tt.expected {
			t.Errorf("ExactUnsigned(%q) = %d, %v; 期望 %d", tt.token, got, ok, tt.expected)
		}
	}
	for _, token := range []string{
		"281629629091840.001",
		"1.8446744073709551616e19",
		"1e2000",
		"-1",
		"0.01",
		"",
	} {
		if got, ok := ExactUnsigned(json.Number(token)); ok {
			t.Errorf("ExactUnsigned(%q) = %d, 期望拒绝", token, got)
		}
	}
}

// 对齐 response_properties.rs:12-31：标识符绝不经过 float64 舍入，
// 字符串与数字两种形态都要解出同一个值；溢出报错而非截断。
func TestIdentifiersNeverRoundThroughFloat(t *testing.T) {
	values := []uint64{0, 1, 32144422, 281629629091840, math.MaxUint64}
	for _, value := range values {
		spelling := []any{json.Number(uint64Text(value)), value}
		for _, form := range spelling {
			got, ok := Unsigned(form)
			if !ok || got != value {
				t.Errorf("Unsigned(%v) = %d, %v; 期望 %d", form, got, ok, value)
			}
		}
	}
	// math.MaxUint64+1 无法用 uint64 表示，直接用十进制文本验证溢出被拒绝。
	if got, ok := Unsigned(json.Number("18446744073709551616")); ok {
		t.Errorf("溢出值被接受: %d", got)
	}
}

func uint64Text(v uint64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// 对齐 response.rs:343-349：带符号边界与 "+00123"。
func TestSignedBoundaries(t *testing.T) {
	if got, ok := Signed(json.Number("-9223372036854775808")); !ok || got != math.MinInt64 {
		t.Errorf("Signed(i64min) = %d, %v", got, ok)
	}
	if got, ok := Signed(json.Number("9223372036854775807")); !ok || got != math.MaxInt64 {
		t.Errorf("Signed(i64max) = %d, %v", got, ok)
	}
	if got, ok := Signed(json.Number("18446744073709551615")); ok {
		t.Errorf("u64max 不应解为 i64: %d", got)
	}
	if got, ok := Signed("-1"); !ok || got != -1 {
		t.Errorf("Signed(\"-1\") = %d, %v", got, ok)
	}
	if _, ok := Signed("-1.5"); ok {
		t.Error("Signed(\"-1.5\") 应拒绝")
	}
}

// 对齐 response.rs:340-345（unsigned 的字符串通路）。
func TestUnsignedStringForms(t *testing.T) {
	for _, s := range []string{"123", "  +00123  ", "0"} {
		got, ok := Unsigned(s)
		if !ok {
			t.Errorf("Unsigned(%q) 应接受", s)
			continue
		}
		want := uint64(0)
		switch s {
		case "123":
			want = 123
		case "  +00123  ":
			want = 123
		}
		if got != want {
			t.Errorf("Unsigned(%q) = %d; 期望 %d", s, got, want)
		}
	}
	for _, s := range []string{"abc", "", "1.5", "0x10", "-1"} {
		if got, ok := Unsigned(s); ok {
			t.Errorf("Unsigned(%q) = %d, 期望拒绝", s, got)
		}
	}
	if got, ok := Unsigned("1.8446744073709551615e19"); !ok || got != math.MaxUint64 {
		t.Errorf("指数字符串应精确解码, got %d %v", got, ok)
	}
	if _, ok := Unsigned(nil); ok {
		t.Error("null 应拒绝")
	}
	if _, ok := Unsigned(true); ok {
		t.Error("boolean 应拒绝")
	}
}

// 对齐 response.rs:350-354：文本 id 保留原始拼写。
func TestTextPreservesSpelling(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{json.Number("123"), "123"},
		{"00123", "00123"},
		{json.Number("1.25"), "1.25"},
		{json.Number("1.8446744073709551615e19"), "18446744073709551615"},
		{json.Number("2.8162962909184e+14"), "281629629091840"},
		{"", ""},
	}
	for _, tt := range cases {
		got, ok := Text(tt.in)
		if !ok || got != tt.want {
			t.Errorf("Text(%v) = %q, %v; 期望 %q", tt.in, got, ok, tt.want)
		}
	}
	if _, ok := Text(nil); ok {
		t.Error("null 文本应为空且不算成功解码")
	}
}

func TestFloatAndBool(t *testing.T) {
	if got, ok := Float("123.45"); !ok || got != 123.45 {
		t.Errorf("Float(\"123.45\") = %v, %v", got, ok)
	}
	if _, ok := Float("1e999"); ok {
		t.Error("无穷大应拒绝")
	}
	if _, ok := Float("abc"); ok {
		t.Error("非数值应拒绝")
	}
	for in, want := range map[string]bool{"true": true, "false": false, "1": true, "0": false} {
		got, ok := Bool(in)
		if !ok || got != want {
			t.Errorf("Bool(%q) = %v, %v; 期望 %v", in, got, ok, want)
		}
	}
	if _, ok := Bool("2"); ok {
		t.Error("Bool(\"2\") 应拒绝")
	}
	if _, ok := Bool(true); !ok {
		t.Error("原生布尔应接受")
	}
}

// Parse 拒绝尾随数据（serde_json::from_slice 语义）。
func TestParseRejectsTrailingData(t *testing.T) {
	if _, err := Parse([]byte(`{"a":1} trailing`)); err == nil {
		t.Error("尾随数据应报错")
	}
	if _, err := Parse([]byte(``)); err == nil {
		t.Error("空输入应报错")
	}
	v, err := Parse([]byte(`  {"a":1}  `))
	if err != nil {
		t.Fatalf("合法输入报错: %v", err)
	}
	if m, ok := v.(map[string]any); !ok || len(m) != 1 {
		t.Errorf("Parse 结果形态不对: %#v", v)
	}
	// 数字必须保留原始 token
	if _, err := Parse([]byte(`2.8162962909184e+14`)); err != nil {
		t.Fatalf("顶层数字报错: %v", err)
	}
}
