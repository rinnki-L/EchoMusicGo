package videokit

import (
	"crypto/rand"
	"encoding/binary"
	"strconv"

	"probe/apierr"
	"probe/apiutil"
)

// RandomTHash 对齐 mv_collect.rs:46-47 / mv_collect_del.rs:46-47：
// OsRng.next_u32() % 0x0fff_ffff 的十进制字符串。
func RandomTHash() (string, error) {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", apierr.New(apierr.KindInternal, "无法生成协议随机数")
	}
	value := binary.BigEndian.Uint32(buf[:]) % 0x0fff_ffff
	return strconv.FormatUint(uint64(value), 10), nil
}

// CollectParams 对齐 mv_collect.rs:33-45 / mv_collect_del.rs:33-45：
// 云收藏（VideoCollect origin）请求的 query 参数；portrait 由调用方转大写。
func CollectParams(id apiutil.Identity, now uint64, portrait string) map[string]string {
	return map[string]string{
		"clienttime": strconv.FormatUint(now, 10),
		"mid":        id.MID,
		"key":        apiutil.TimestampKey(now),
		"dfid":       id.DFID,
		"clientver":  "11440",
		"appid":      "3116",
		"p":          portrait,
	}
}

// DecryptResponse 对齐 mv_collect.rs:66-71 / mv_collect_del.rs:66-71：
// 响应首字节是 '{' 则视为明文，否则用信封解密。
func DecryptResponse(envelope *apiutil.PlaylistEnvelope, response []byte) ([]byte, error) {
	if len(response) > 0 && response[0] == '{' {
		return response, nil
	}
	plain, err := envelope.Decrypt(response)
	if err != nil {
		return nil, apierr.Decode()
	}
	return plain, nil
}

// UpperASCII 把 ASCII 小写字母转大写（对齐 Rust to_uppercase 对 hex 的效果）。
func UpperASCII(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}
