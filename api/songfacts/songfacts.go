// Package songfacts 提供歌曲端点共享的纯数值/布尔转换。
//
// 对齐上游 util/numeric.rs 的 boolean 与各模块里
// `rate.and_then(|v| v.checked_mul(1000))` 的写法。本包不注册 operation、
// 不访问网络/时钟/全局状态。
package songfacts

import "math"

// Boolean 对齐 util/numeric.rs:6-14：0→false，1→true，其余（含 nil）→nil。
func Boolean(v *uint32) *bool {
	if v == nil {
		return nil
	}
	switch *v {
	case 0:
		b := false
		return &b
	case 1:
		b := true
		return &b
	default:
		return nil
	}
}

// Mul1000 对齐 `v.checked_mul(1000)`：nil 或溢出 → nil。
func Mul1000(v *uint64) *uint64 {
	if v == nil {
		return nil
	}
	if *v > math.MaxUint64/1000 {
		return nil
	}
	out := *v * 1000
	return &out
}
