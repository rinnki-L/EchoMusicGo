package songfacts

import (
	"math"
	"testing"
)

func u32(v uint32) *uint32 { return &v }
func u64(v uint64) *uint64 { return &v }

func TestBoolean(t *testing.T) {
	tests := []struct {
		name string
		in   *uint32
		want *bool
	}{
		{"nil", nil, nil},
		{"zero", u32(0), boolPtr(false)},
		{"one", u32(1), boolPtr(true)},
		{"two", u32(2), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Boolean(tc.in)
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("Boolean=%v，期望 %v", got, tc.want)
			}
		})
	}
}

func TestMul1000(t *testing.T) {
	if got := Mul1000(nil); got != nil {
		t.Fatalf("nil 应返回 nil: %v", *got)
	}
	if got := Mul1000(u64(128)); got == nil || *got != 128000 {
		t.Fatalf("Mul1000(128)=%v", got)
	}
	if got := Mul1000(u64(math.MaxUint64)); got != nil {
		t.Fatalf("溢出应返回 nil: %v", *got)
	}
	if got := Mul1000(u64(math.MaxUint64 / 1000)); got == nil || *got != (math.MaxUint64/1000)*1000 {
		t.Fatalf("边界值=%v", got)
	}
}

func boolPtr(b bool) *bool { return &b }
