// Package apiutil 实现所有端点共用的请求底座：签名、请求装配、响应处理、
// 协议加解密与验证挑战。逐函数对齐 EchoMusicNext crates/echo-api/src/util/。
package apiutil

import (
	"crypto/md5"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
)

// 签名盐。按契约 §4 的占位符填写，由环境在写入前替换为真实协议常量，
// 与上游 signature.rs:6/31/46 的字节序列一致。
const (
	saltAndroid = "LnT6xpN3khm36zse0QzvmgTZ3waWdRSA"
	saltWeb     = "NVPh5oo715z5DIWAeQlhMDsWXXQV4hwt"
	saltAlbum   = "OIlwieks28dk2k092lksi2UIkp"

	trackerSalt = "185672dd44712f60bb1736df5a377e823116"
	cloudPrefix = "musicclound"
	cloudSalt   = "20026ebd1ac3134c880bda6a2194537843caa0162e2e7"
)

// SignatureAndroid 对齐 signature.rs:5-18：salt + 按 key 排序的 key=value 串 + body + salt，
// 取小写 MD5 hex。params 等价于 Rust BTreeMap（按 key 的字节序排序）。
func SignatureAndroid(params map[string]string, body []byte) string {
	return signed(saltAndroid, params, body, true)
}

// SignatureWeb 对齐 signature.rs:30-42：与 android 同构，仅盐不同。
func SignatureWeb(params map[string]string, body []byte) string {
	return signed(saltWeb, params, body, true)
}

// AlbumCoverSignature 对齐 signature.rs:45-56：salt + 排序 key=value + salt，不含 body。
func AlbumCoverSignature(params map[string]string) string {
	return signed(saltAlbum, params, nil, false)
}

// TrackerKey 对齐 signature.rs:21-27：md5(hash + salt + mid + userID)。
// hash 由调用方（song_url_auth）先转小写，本函数不重复转换。
func TrackerKey(hash, mid string, userID uint64) string {
	digest := md5.Sum([]byte(hash + trackerSalt + mid + strconv.FormatUint(userID, 10)))
	return hex.EncodeToString(digest[:])
}

// CloudKey 对齐 signature.rs:58-64：md5("musicclound" + hash + salt)。
func CloudKey(hash string) string {
	digest := md5.Sum([]byte(cloudPrefix + hash + cloudSalt))
	return hex.EncodeToString(digest[:])
}

// signed 实现三种签名共用的字节序列化： salt ∥ (key=value)* ∥ [body] ∥ salt。
// Go 的 sort.Strings 按 UTF-8 字节序，与 Rust BTreeMap<String> 的 Ord 一致。
func signed(salt string, params map[string]string, body []byte, withBody bool) string {
	h := md5.New()
	h.Write([]byte(salt))
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		h.Write([]byte(key))
		h.Write([]byte{'='})
		h.Write([]byte(params[key]))
	}
	if withBody {
		h.Write(body)
	}
	h.Write([]byte(salt))
	return hex.EncodeToString(h.Sum(nil))
}

// signatureParamsUsed 供测试交叉验证用：返回排序后的 key=value 拼接串。
func signatureParamsUsed(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, key := range keys {
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(params[key])
	}
	return b.String()
}
