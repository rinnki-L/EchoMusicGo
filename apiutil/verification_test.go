package apiutil

import (
	"encoding/json"
	"math"
	"testing"
)

// 防的回归：挑战事件 id 的优先级（ssaCode > header > data.event_id）被改乱，
// 或没有 20028/status=0 证据时误判为挑战。
func TestChallengePriorityAndEvidence(t *testing.T) {
	body := []byte(`{"ssaCode":"body","status":0,"data":{"event_id":"nested"}}`)
	if got := Challenge("header", body); got == nil || got.EventID != "body" {
		t.Fatalf("body.ssaCode 应优先: %+v", got)
	}
	body = []byte(`{"status":0,"data":{"event_id":"nested"}}`)
	if got := Challenge("header", body); got == nil || got.EventID != "header" {
		t.Fatalf("header 次之: %+v", got)
	}
	body = []byte(`{"status":0,"data":{"event_id":"nested"}}`)
	if got := Challenge("", body); got == nil || got.EventID != "nested" {
		t.Fatalf("data.event_id 最后: %+v", got)
	}
	body = []byte(`{"ssaCode":"x","error_code":20028}`)
	if got := Challenge("", body); got == nil || got.EventID != "x" {
		t.Fatalf("error_code=20028 应成立: %+v", got)
	}
	for _, raw := range []string{
		`{"ssaCode":"x","status":1,"error_code":0}`,
		`{"status":0,"data":{"event_id":"  "}}`,
		`{"status":0}`,
		`not-json`,
	} {
		if got := Challenge("", []byte(raw)); got != nil {
			t.Errorf("Challenge(%s)=%+v，期望 nil", raw, got)
		}
	}
}

// 防的回归：JSON truthiness / string / number 的 Rust 对齐语义被改成 Go 直觉。
func TestVerificationCoercions(t *testing.T) {
	truthyCases := []struct {
		in   any
		want bool
	}{
		{nil, false}, {false, false}, {true, true},
		{json.Number("0"), false}, {json.Number("2"), true},
		{"", false}, {"x", true},
		{[]any{}, true}, {map[string]any{}, true},
	}
	for _, c := range truthyCases {
		if got := truthy(c.in); got != c.want {
			t.Errorf("truthy(%#v)=%v，期望 %v", c.in, got, c.want)
		}
	}

	stringCases := []struct {
		in   any
		want string
	}{
		{nil, "null"},
		{"x", "x"},
		{[]any{"a", nil, json.Number("2")}, "a,,2"},
		{map[string]any{}, "[object Object]"},
		{true, "true"},
		{json.Number("2.5"), "2.5"},
		{struct{}{}, ""},
	}
	for _, c := range stringCases {
		if got := coerceString(c.in); got != c.want {
			t.Errorf("coerceString(%#v)=%q，期望 %q", c.in, got, c.want)
		}
	}

	numberCases := []struct {
		in   any
		want float64
		nan  bool
	}{
		{nil, 0, false}, {true, 1, false}, {false, 0, false},
		{json.Number("2.5"), 2.5, false},
		{" 0x10 ", 16, false},
		{"0o10", 8, false},
		{"0B11", 3, false},
		{"", 0, false},
		{" 2.5 ", 2.5, false},
		{"nope", 0, true},
		{map[string]any{}, 0, true},
		{struct{}{}, 0, true},
	}
	for _, c := range numberCases {
		got := coerceNumber(c.in)
		if c.nan {
			if !math.IsNaN(got) {
				t.Errorf("coerceNumber(%#v)=%v，期望 NaN", c.in, got)
			}
		} else if got != c.want {
			t.Errorf("coerceNumber(%#v)=%v，期望 %v", c.in, got, c.want)
		}
	}
}
