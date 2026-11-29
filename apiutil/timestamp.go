package apiutil

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
)

// timestampKeySecret 对齐上游 `3116LnT6xpN3khm36zse0QzvmgTZ3waWdRSA11440`（util/cloudlist.rs:51-56、
// util/user_protocol.rs:16-21、module/user_info.rs:62-65 三处共用同一公式）。
// 占位符由环境在写入前替换为真实协议常量，按上游原样保留，不猜、不展开。
const timestampKeySecret = "3116LnT6xpN3khm36zse0QzvmgTZ3waWdRSA11440"

// TimestampKey 计算上游 keyed_time / timestamp_key：md5(secret + time) 小写 hex。
// 上游实测（user_info.rs:62-65）：单占位符前缀直接拼 time，不拼 3116/11440。
func TimestampKey(timeMS uint64) string {
	sum := md5.Sum([]byte(fmt.Sprintf("%s%d", timestampKeySecret, timeMS)))
	return hex.EncodeToString(sum[:])
}
