package ui

import (
	"math"
	"testing"
)

func TestClampUnitHandlesNaN(t *testing.T) {
	if got := clampUnit(math.NaN()); got != 1.0 {
		t.Fatalf("clampUnit(NaN) = %v, want 1.0", got)
	}
	if got := clampUnit(-1); got != 0 {
		t.Fatalf("clampUnit(-1) = %v", got)
	}
	if got := clampUnit(volumeMax + 1); got != volumeMax {
		t.Fatalf("clampUnit(超上限) = %v", got)
	}
}
