package album_detail

import "testing"

// TestHeatQualitySomeZero 对齐 album_detail.rs:107-108 `parse().ok()`：
// 解析成功即 Some（含 0），仅解析失败/越界为 None。
func TestHeatQualitySomeZero(t *testing.T) {
	t.Run("zero_is_some", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{"album_id":"1","heat":"0","quality":"0"}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.Heat == nil || *got.Heat != 0 {
			t.Fatalf("heat=%v，\"0\" 应保留 Some(0)", got.Heat)
		}
		if got.Quality == nil || *got.Quality != 0 {
			t.Fatalf("quality=%v，\"0\" 应保留 Some(0)", got.Quality)
		}
	})

	t.Run("nonzero_is_some", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{"album_id":"1","heat":"123","quality":"9"}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.Heat == nil || *got.Heat != 123 || got.Quality == nil || *got.Quality != 9 {
			t.Fatalf("heat=%v quality=%v", got.Heat, got.Quality)
		}
	})

	t.Run("parse_failure_is_none", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{"album_id":"1","heat":"abc","quality":"x"}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.Heat != nil || got.Quality != nil {
			t.Fatalf("非数字应 None: heat=%v quality=%v", got.Heat, got.Quality)
		}
	})

	t.Run("overflow_is_none", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{"album_id":"1","heat":"18446744073709551616","quality":"4294967296"}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.Heat != nil {
			t.Fatalf("u64 越界应 None，得 %v", *got.Heat)
		}
		if got.Quality != nil {
			t.Fatalf("u32 越界应 None，得 %v", *got.Quality)
		}
	})
}
