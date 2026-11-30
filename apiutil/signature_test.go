package apiutil

import (
	"strings"
	"testing"
)

// 上游固定向量：crates/echo-api/tests/protocol.rs:117-165。
// 只断言哈希结果，失败信息里不打印盐值（盐是真实协议常量，属凭证）。
func TestSignatureAndroidMatchesProtocolVector(t *testing.T) {
	params := map[string]string{
		"z":         "中文",
		"appid":     "3116",
		"clientver": "201",
		"mid":       "fixture-device",
	}
	got := SignatureAndroid(params, []byte(`{"query":"音乐"}`))
	if got != "d3bf3b33b8232ccd958207b21ec37a2b" {
		t.Fatalf("android 签名与 protocol.rs:126-135 向量不符: got=%s want=d3bf3b33b8232ccd958207b21ec37a2b", got)
	}
}

func TestSignatureAndroidMatchesBinaryBodyVector(t *testing.T) {
	// protocol.rs:136-144：body 按原始字节参与，不做 UTF-8 文本化。
	params := map[string]string{
		"hash":   "FIXTURE",
		"userid": "123",
		"appid":  "3116",
	}
	got := SignatureAndroid(params, []byte{0, 255, 128, 32})
	if got != "309f8f751b9c940b11395db98934faf8" {
		t.Fatalf("android 二进制 body 向量不符: got=%s want=309f8f751b9c940b11395db98934faf8", got)
	}
}

func TestSignatureWebMatchesProtocolVector(t *testing.T) {
	// protocol.rs:151-165：H5 签名同构，仅盐不同。
	params := map[string]string{
		"appid":      "1001",
		"clienttime": "1700000000",
		"qrcode_txt": "https://example.invalid/?a=1&",
	}
	got := SignatureWeb(params, nil)
	if got != "1e8faf77fa53393477ae940efe2e17f1" {
		t.Fatalf("web 签名与 protocol.rs:158-164 向量不符: got=%s want=1e8faf77fa53393477ae940efe2e17f1", got)
	}
}

func TestTrackerKeyMatchesProtocolVector(t *testing.T) {
	// protocol.rs:117-120：tracker_key(hash, mid, userid)，hash 由调用方小写化。
	got := TrackerKey("0123456789abcdef0123456789abcdef", "fixture-device", 123)
	if got != "8f19054f7ee833dcf695433c4c6815c9" {
		t.Fatalf("tracker key 与 protocol.rs:117-120 向量不符: got=%s want=8f19054f7ee833dcf695433c4c6815c9", got)
	}
}

// 参数排序对齐 Rust BTreeMap：按 key 字节序，与 map 插入顺序无关。
func TestSignatureParameterOrderIndependent(t *testing.T) {
	a := map[string]string{"appid": "3116", "clientver": "201", "mid": "fixture-device", "z": "中文"}
	b := map[string]string{"z": "中文", "mid": "fixture-device", "clientver": "201", "appid": "3116"}
	if SignatureAndroid(a, []byte(`{"query":"音乐"}`)) != SignatureAndroid(b, []byte(`{"query":"音乐"}`)) {
		t.Fatal("签名依赖 map 迭代顺序，应只按 key 排序")
	}
	if signatureParamsUsed(a) != "appid=3116clientver=201mid=fixture-devicez=中文" {
		t.Fatalf("参数拼接串=%q", signatureParamsUsed(a))
	}
}

// 空值不参与过滤：上游 BTreeMap 中存在的 key 即使值为空也写进签名串。
func TestSignatureKeepsEmptyValues(t *testing.T) {
	withEmpty := map[string]string{"a": "", "b": "1"}
	if signatureParamsUsed(withEmpty) != "a=b=1" {
		t.Fatalf("空值应保留为 key=：%q", signatureParamsUsed(withEmpty))
	}
	if SignatureAndroid(withEmpty, nil) == SignatureAndroid(map[string]string{"b": "1"}, nil) {
		t.Fatal("空值被过滤后签名与不含该键相同，与上游 BTreeMap 语义不符")
	}
}

// body 参与签名：body 变化必须改变哈希；album cover 不含 body。
func TestSignatureBodyParticipation(t *testing.T) {
	params := map[string]string{"appid": "3116"}
	if SignatureAndroid(params, []byte(`{}`)) == SignatureAndroid(params, nil) {
		t.Fatal("android 签名未把 body 计入")
	}
	if SignatureWeb(params, []byte(`{}`)) == SignatureWeb(params, nil) {
		t.Fatal("web 签名未把 body 计入")
	}
	if AlbumCoverSignature(params) == SignatureAndroid(params, nil) {
		t.Fatal("album cover 签名不应与 android 同盐/同序列化")
	}
}

func TestTrackerKeyUsesExactHashBytes(t *testing.T) {
	// 函数本身不大小写归一：调用方负责先 ToLower（signature.rs:21-27 注释）。
	lower := TrackerKey("abcdef0123456789abcdef0123456789", "m", 1)
	upper := TrackerKey(strings.ToUpper("abcdef0123456789abcdef0123456789"), "m", 1)
	if lower == upper {
		t.Fatal("TrackerKey 不应自行归一 hash 大小写")
	}
	if TrackerKey("abcdef0123456789abcdef0123456789", "m", 1) == TrackerKey("abcdef0123456789abcdef0123456789", "m", 2) {
		t.Fatal("TrackerKey 未包含 userID")
	}
	if TrackerKey("abcdef0123456789abcdef0123456789", "m", 1) == TrackerKey("abcdef0123456789abcdef0123456789", "n", 1) {
		t.Fatal("TrackerKey 未包含 mid")
	}
}

func TestCloudKeyStable(t *testing.T) {
	// 同 hash 必须稳定、不同 hash 必须不同；不打印盐。
	a := CloudKey("FIXTURE")
	if len(a) != 32 || strings.ToLower(a) != a {
		t.Fatalf("CloudKey 应为 32 位小写 hex: %q", a)
	}
	if a != CloudKey("FIXTURE") || a == CloudKey("OTHER") {
		t.Fatal("CloudKey 不稳定或未包含 hash")
	}
}
