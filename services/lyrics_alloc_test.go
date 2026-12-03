package services

import (
	"runtime"
	"strings"
	"testing"
)

func allocBytes(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// 防的回归：KRC 解码改成保留整份原始字节/每行重复解压，长歌词内存成倍增长。
func TestDecodeKRCLargePayloadMemoryBounded(t *testing.T) {
	const lines = 2000
	plain := "[offset:0]\n" + strings.Repeat("[1000,900]<0,300,0>晴天 <300,300,0>的 <600,300,0>故事\n", lines)
	encoded := buildKRC(t, plain)
	doc, err := DecodeLyrics("krc", "base64", encoded)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != lines {
		t.Fatalf("lines=%d want %d", len(doc.Lines), lines)
	}
	if got := allocBytes(func() {
		if _, err := DecodeLyrics("krc", "base64", encoded); err != nil {
			t.Fatal(err)
		}
	}); got > 8<<20 {
		t.Fatalf("2000 行 KRC 单次解码分配 %d B，期望 ≤ 8 MiB（100 行实测约 111 KiB）", got)
	}
}
