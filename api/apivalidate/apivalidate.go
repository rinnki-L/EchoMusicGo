// Package apivalidate 提供 45 个端点共享的通用入参校验纯函数。
//
// 对齐上游 song_climax.rs:53 valid_hash、recommendation_song.rs:154 decimal
// 与各端点的分页校验模式。全部纯函数、无状态，错误统一由 apierr 工厂产生。
package apivalidate

import (
	"fmt"

	"probe/apierr"
)

// Hash32 校验 32 位 ASCII hex 字符串（对齐 song_climax.rs:53-55 的 valid_hash：
// 长度恰好 32 且每个字节是 ASCII 十六进制数字）。大小写均可。
func Hash32(s string) bool {
	if len(s) != 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// DecimalID 校验「纯数字 ID 字符串」：非空且全部为 ASCII 数字（0-9），
// 拒绝空串、负号、小数点、空白、前导 '+' 与科学计数法。
// 用途：query 形态校验（如 category_id/tag_ids 必须是纯数字串）。
// 与 recommend.Decimal 的区别：后者对齐 Rust u64::from_str，接受前导 '+'；
// 本函数更严格（只认 0-9），两者用途不同，勿混用。需要精确数值时调用方用
// jsonutil.Unsigned。
func DecimalID(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Page 校验分页参数：page 必须 >0，size 必须在 [min, max] 闭区间。
// 失败时返回 apierr.KindInput 错误（不含任何凭证/URL/签名）。
func Page(page, size, min, max uint32) error {
	if page == 0 {
		return apierr.New(apierr.KindInput, "页码无效")
	}
	if size < min || size > max {
		return apierr.New(apierr.KindInput, fmt.Sprintf("每页数量须在 %d 到 %d 之间", min, max))
	}
	return nil
}
