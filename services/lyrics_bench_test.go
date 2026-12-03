package services

import (
	"strings"
	"testing"
)

// KRC 解码在切歌/滚动时反复调用；基准覆盖 zlib 解压 + 逐字解析。
func BenchmarkDecodeKRC(b *testing.B) {
	plain := "[offset:0]\n" + strings.Repeat("[1000,900]<0,300,0>晴天 <300,300,0>的 <600,300,0>故事\n", 100)
	encoded := buildKRC(b, plain)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeLyrics("krc", "base64", encoded); err != nil {
			b.Fatal(err)
		}
	}
}
