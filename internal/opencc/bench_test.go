package opencc

import "testing"

const benchLyric = "因为你这里的群众，峰回路转。这是一段用于基准测试的中文歌词文本，用来观察简繁转换的吞吐与分配。"

// BenchmarkConvertS2T 记录 s2t 的吞吐与内存分配，供 CI 性能趋势观察（不设阈值）。
func BenchmarkConvertS2T(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Convert(benchLyric, "s2t"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkConvertVariants 记录 s2t-variants（两段词典）的开销。
func BenchmarkConvertVariants(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Convert(benchLyric, "s2t-variants"); err != nil {
			b.Fatal(err)
		}
	}
}
