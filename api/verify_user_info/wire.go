package verify_user_info

import (
	"encoding/json"
	"strconv"
	"strings"
)

// 响应只消费 status 与三种错误码拼写；上游 Wire 没有 deny_unknown_fields
// （verify_user_info.rs:19-28），因此 data/error_msg 等其余键一律忽略。
type wire struct {
	Status    any `json:"status"`
	ErrorCode any `json:"error_code"`
	ErrCode   any `json:"err_code"`
	Errcode   any `json:"errcode"`
}

// wireInteger 对齐 verify_user_info.rs:29-42 的 WireNumber：只接受数字字面量或
// 字符串（字符串先 trim 再按 i64 解析）。布尔/对象/数组/null 一律解码失败。
func wireInteger(value any) (int64, bool) {
	switch typed := value.(type) {
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return n, err == nil
	case json.Number:
		// serde 的 i64 只接受整数字面量，因此 "1.0"/"1e3" 这类 token 同样失败。
		n, err := strconv.ParseInt(typed.String(), 10, 64)
		return n, err == nil
	}
	return 0, false
}
