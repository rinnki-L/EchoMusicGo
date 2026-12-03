package jsonutil

import (
	"runtime"
	"testing"
)

func allocBytes(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// 防的回归：解码器改成先做一份深拷贝/反复反射建表，导致大响应多分配数倍内存。
func TestDecodePageAllocationsBounded(t *testing.T) {
	raw := []byte(benchPageJSON)
	allocs := testing.AllocsPerRun(20, func() {
		var page benchPage
		if err := Decode(raw, &page); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 256 {
		t.Fatalf("Decode 分配次数 %.0f，期望 ≤ 256（实测基线 184）", allocs)
	}
	if got := allocBytes(func() {
		var page benchPage
		_ = Decode(raw, &page)
	}); got > 16<<10 {
		t.Fatalf("Decode 单次分配 %d B，期望 ≤ 16 KiB（实测基线 7.3 KiB）", got)
	}
}
