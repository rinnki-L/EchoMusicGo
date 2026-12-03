package apiutil

import (
	"runtime"
	"testing"
)

// allocBytes 返回 fn 一次执行的总分配字节数。用 TotalAlloc（单调累计）而不是
// HeapAlloc，避免 GC 时机影响断言。阈值取 2026-12-03 本机实测的约 3.5 倍，
// 只拦「每次签名突然分配 KB 级」这类回归；不锁定具体分配次数。
func allocBytes(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// 防的回归：签名路径被改成每次构建大字符串/复制 body，导致每请求分配暴涨。
func TestSignatureAllocationsBounded(t *testing.T) {
	params := map[string]string{
		"appid": "3116", "clientver": "11440", "mid": "fixture-device",
		"dfid": "-", "uuid": "-", "clienttime": "1700000000",
	}
	body := []byte(`{"query":"音乐","page":1,"pagesize":30}`)
	allocs := testing.AllocsPerRun(20, func() { _ = SignatureAndroid(params, body) })
	if allocs > 8 {
		t.Fatalf("SignatureAndroid 分配次数 %.0f，期望 ≤ 8（实测基线 3）", allocs)
	}
	if got := allocBytes(func() { _ = SignatureAndroid(params, body) }); got > 512 {
		t.Fatalf("SignatureAndroid 单次分配 %d B，期望 ≤ 512（实测基线 144 B）", got)
	}
}
