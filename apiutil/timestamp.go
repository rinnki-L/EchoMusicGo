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
// 上游 util/cloudlist.rs:51-56 的 format! 字面量是 "3116"+saltAndroid+"11440"+{time}，
// 前 41 字符已烘焙进 timestampKeySecret，所以这里只需再拼 time。
func TimestampKey(timeMS uint64) string {
	sum := md5.Sum([]byte(fmt.Sprintf("%s%d", timestampKeySecret, timeMS)))
	return hex.EncodeToString(sum[:])
}

// GradeKey 对齐上游 module/user_grade_info.rs:120-123 的 key：
// md5("3116" + saltAndroid + "10597" + time)。time 是该端点使用的秒级时间戳；
// 复用本文件已落库的盐常量（不得展开/替换），不新造协议常量。
func GradeKey(timeSeconds uint64) string {
	secret := "3116" + saltAndroid + "10597"
	sum := md5.Sum([]byte(fmt.Sprintf("%s%d", secret, timeSeconds)))
	return hex.EncodeToString(sum[:])
}
