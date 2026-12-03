package apiutil

import "testing"

// 签名是每个请求的热路径；基准用于观察排序/拼接/哈希的开销漂移。
// 阈值/内存断言见 signature_alloc_test.go（先实测再固定）。
func BenchmarkSignatureAndroid(b *testing.B) {
	params := map[string]string{
		"appid": "3116", "clientver": "11440", "mid": "fixture-device",
		"dfid": "-", "uuid": "-", "clienttime": "1700000000",
	}
	body := []byte(`{"query":"音乐","page":1,"pagesize":30}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SignatureAndroid(params, body)
	}
}

func BenchmarkSignatureWeb(b *testing.B) {
	params := map[string]string{
		"appid": "1001", "clienttime": "1700000000",
		"qrcode_txt": "https://example.invalid/?a=1&",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SignatureWeb(params, nil)
	}
}

func BenchmarkTrackerKey(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = TrackerKey("0123456789abcdef0123456789abcdef", "fixture-device", 123)
	}
}
