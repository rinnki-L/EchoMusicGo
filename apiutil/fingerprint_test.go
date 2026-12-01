package apiutil

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
	"time"

	"probe/apierr"
)

// zeroReader 给注入路径提供全零随机流，让指纹生成在测试里完全可复现。
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// TestFingerprintAESMatchesLegacyCryptoJSGolden 对齐上游
// generate_simulate.rs:125-141 的 legacy CryptoJS 黄金向量（470c938）。
// 同时做反向解密，避免「常量抄错 + 加密同步错」两边一起骗过测试。
func TestFingerprintAESMatchesLegacyCryptoJSGolden(t *testing.T) {
	const want = "KRTM4dgOPoV8Yj9lLvQp8wNMJcGgTTx6ruq1m5hHyno="
	key := []byte("0123456789abcdef")
	encrypted, err := Aes128Bytes([]byte("native-fingerprint-golden"), key, []byte(fingerprintIV))
	if err != nil {
		t.Fatalf("Aes128Bytes: %v", err)
	}
	if got := base64.StdEncoding.EncodeToString(encrypted); got != want {
		t.Fatalf("AES-128-CBC 黄金向量不符：got=%q", got)
	}
	raw, err := base64.StdEncoding.DecodeString(want)
	if err != nil {
		t.Fatalf("黄金向量不是合法 base64: %v", err)
	}
	plain, err := cbcDecrypt(raw, key, []byte(fingerprintIV), 16)
	if err != nil {
		t.Fatalf("黄金向量解密失败: %v", err)
	}
	if string(plain) != "native-fingerprint-golden" {
		t.Fatalf("黄金向量解回 %q", plain)
	}
}

// TestGenerateFingerprintDeterministicRoundTrip 用全零随机流与固定时钟，
// 校验明文结构、AES key 推导与 SID 形态（generate_simulate.rs:34-123）。
func TestGenerateFingerprintDeterministicRoundTrip(t *testing.T) {
	id := Identity{UserID: 7, MID: "MID-X", DFID: "DFID-Y", RenderFingerprint: "render-fp"}
	clock := func() time.Time { return time.UnixMilli(1700000000123) }
	fp, err := generateFingerprint(id, zeroReader{}, clock)
	if err != nil {
		t.Fatalf("generateFingerprint: %v", err)
	}

	// sid = RSA-2048 OAEP-SHA256 密文；edt = AES-128 分组密文。
	sid, err := base64.StdEncoding.DecodeString(fp.SID)
	if err != nil || len(sid) != 256 {
		t.Fatalf("sid 形态不符：len=%d err=%v", len(sid), err)
	}
	edt, err := base64.StdEncoding.DecodeString(fp.EDT)
	if err != nil || len(edt) == 0 || len(edt)%16 != 0 {
		t.Fatalf("edt 形态不符：len=%d err=%v", len(edt), err)
	}

	// key = md5(16 字节熵) 的 hex 前 16 个 ASCII 字节（全零熵可复算）。
	sum := md5.Sum(make([]byte, 16))
	key := []byte(hex.EncodeToString(sum[:]))[:16]
	plain, err := cbcDecrypt(edt, key, []byte(fingerprintIV), 16)
	if err != nil {
		t.Fatalf("edt 无法用推导出的 key 解开: %v", err)
	}
	text := string(plain)
	prefix := "mid=MID-X;userid=7;dfid=DFID-Y;webgl=render-fp;webdriver=0;ts=1700000000123;data="
	if !strings.HasPrefix(text, prefix) {
		t.Fatalf("明文前缀不符: %q", head(text, len(prefix)+40))
	}
	// 全零随机流：sentinel=u32::MAX，elapsed 从 5 起，points=30，起点 (200,200)、终点 (500,80)。
	// 事件本身以 ":" 拼接两半，因此这里按子串断言而不是切分。
	if !strings.HasPrefix(text, prefix+"5,0,0:5,4294967295,0:5,0,0:5,4294967295,0:") {
		t.Fatalf("首个事件不符: %q", head(strings.TrimPrefix(text, prefix), 64))
	}
	if !strings.Contains(text, ":6,5,0,750,500:6,4294967295,0,750,500:") {
		t.Fatalf("按键事件不符: %q", head(strings.TrimPrefix(text, prefix), 96))
	}
	// 收尾事件第二段用原始终点（500,80），第一段是抖动后取整的坐标。
	if !strings.HasSuffix(text, ":3,4294967295,1,500,80") {
		t.Fatalf("收尾事件不符: %q", head(text[max(0, len(text)-64):], 64))
	}
	if !regexp.MustCompile(`:3,\d+,1,\d+,\d+:3,4294967295,1,500,80$`).MatchString(text) {
		t.Fatalf("收尾事件坐标应为整数: %q", head(text[max(0, len(text)-64):], 64))
	}
}

// TestGenerateFingerprintRandomWebglWhenAbsent 对齐 generate_simulate.rs:94-98：
// 渲染指纹为空时取随机 64 位十进制。
func TestGenerateFingerprintRandomWebglWhenAbsent(t *testing.T) {
	id := Identity{MID: "m", DFID: "d", RenderFingerprint: ""}
	fp, err := generateFingerprint(id, zeroReader{}, func() time.Time { return time.UnixMilli(1) })
	if err != nil {
		t.Fatalf("generateFingerprint: %v", err)
	}
	edt, err := base64.StdEncoding.DecodeString(fp.EDT)
	if err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(make([]byte, 16))
	key := []byte(hex.EncodeToString(sum[:]))[:16]
	plain, err := cbcDecrypt(edt, key, []byte(fingerprintIV), 16)
	if err != nil {
		t.Fatal(err)
	}
	// 全零随机流的 next_u64 = 0。
	if !strings.Contains(string(plain), ";webgl=0;webdriver=0;") {
		t.Fatalf("缺省渲染指纹应为随机十进制: %q", head(string(plain), 96))
	}
}

// TestGenerateFingerprintClockError 对齐 generate_simulate.rs:99-102：时钟早于
// epoch 时报 clock，而不是生成负时间戳。
func TestGenerateFingerprintClockError(t *testing.T) {
	_, err := generateFingerprint(Identity{MID: "m", DFID: "d"}, zeroReader{},
		func() time.Time { return time.Unix(-1, 0) })
	if err == nil {
		t.Fatal("期望 clock 错误")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindClock {
		t.Fatalf("错误类型=%v", err)
	}
}

// TestVerificationPublicKeyIsEmbedded 钉住公钥文件已随包嵌入且是 2048-bit RSA。
func TestVerificationPublicKeyIsEmbedded(t *testing.T) {
	if len(verificationPublicKeyPEM) == 0 {
		t.Fatal("验证公钥未嵌入")
	}
	key, err := parseVerificationPublicKey()
	if err != nil {
		t.Fatalf("解析验证公钥: %v", err)
	}
	if key.N.BitLen() != 2048 {
		t.Fatalf("公钥位数=%d，期望 2048", key.N.BitLen())
	}
}

func head(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
