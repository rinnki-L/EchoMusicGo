package apiutil

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
)

// timestampKeySecret 对齐上游 util/cloudlist.rs:51-56 的 keyed_time 前缀：
// 它是 "3116" + saltAndroid + "11440" 拼成的 41 字符常量（值随源码落库，
// 与上游逐字节一致，不需要注入；同一公式在 util/user_protocol.rs:16-21 与
// module/user_info.rs:62-65 复用）。不得展开、替换或猜值。
const timestampKeySecret = "3116" + saltAndroid + "11440"

// TimestampKey 计算上游 keyed_time / timestamp_key：md5(secret + time) 小写 hex。
// 上游实测（user_info.rs:62-65）：单占位符前缀直接拼 time，不拼 3116/11440。
func TimestampKey(timeMS uint64) string {
	sum := md5.Sum([]byte(fmt.Sprintf("%s%d", timestampKeySecret, timeMS)))
	return hex.EncodeToString(sum[:])
}
