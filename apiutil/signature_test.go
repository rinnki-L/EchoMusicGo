package apiutil

import (
	"crypto/md5"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"
)

// 下列固定向量逐字摘自 EchoMusicNext crates/echo-api/tests/protocol.rs:116-163，
// 是该线唯一权威的签名断言来源。
func TestSignatureFixedVectors(t *testing.T) {
	t.Run("tracker_key", func(t *testing.T) {
		got := TrackerKey("0123456789abcdef0123456789abcdef", "fixture-device", 123)
		want := "8f19054f7ee833dcf695433c4c6815c9"
		if got != want {
			t.Fatalf("TrackerKey = %q, want %q", got, want)
		}
	})
	t.Run("android text and binary body", func(t *testing.T) {
		p := map[string]string{
			"z":         "中文",
			"appid":     "3116",
			"clientver": "201",
			"mid":       "fixture-device",
		}
		if got, want := SignatureAndroid(p, []byte(`{"query":"音乐"}`)), "d3bf3b33b8232ccd958207b21ec37a2b"; got != want {
			t.Fatalf("SignatureAndroid(text) = %q, want %q", got, want)
		}
		p2 := map[string]string{"hash": "FIXTURE", "userid": "123", "appid": "3116"}
		if got, want := SignatureAndroid(p2, []byte{0, 255, 128, 32}), "309f8f751b9c940b11395db98934faf8"; got != want {
			t.Fatalf("SignatureAndroid(binary) = %q, want %q", got, want)
		}
	})
	t.Run("web", func(t *testing.T) {
		p := map[string]string{
			"appid":      "1001",
			"clienttime": "1700000000",
			"qrcode_txt": "https://example.invalid/?a=1&",
		}
		if got, want := SignatureWeb(p, nil), "1e8faf77fa53393477ae940efe2e17f1"; got != want {
			t.Fatalf("SignatureWeb = %q, want %q", got, want)
		}
	})
}

// 上游未给 album_cover / cloud_key 固定向量。用独立参考实现（仅拼接字符串 +
// md5.Sum，不复用被测的 signed/hex 序列化路径）交叉验证算法与字节序。
func TestSignatureReferenceCrossCheck(t *testing.T) {
	ref := func(parts ...string) string {
		sum := md5.Sum([]byte(strings.Join(parts, "")))
		return hex.EncodeToString(sum[:])
	}
	params := map[string]string{
		"z": "中文", "appid": "3116", "clientver": "201", "mid": "d",
		"10": "ten", "2": "two",
	}
	keys := []string{"10", "2", "appid", "clientver", "mid", "z"}
	var kv strings.Builder
	for _, k := range keys {
		kv.WriteString(k)
		kv.WriteByte('=')
		kv.WriteString(params[k])
	}
	serialized := kv.String()
	if got := signatureParamsUsed(params); got != serialized {
		t.Fatalf("sorted serialization = %q, want %q", got, serialized)
	}
	if got, want := AlbumCoverSignature(params), ref(saltAlbum, serialized, saltAlbum); got != want {
		t.Fatalf("AlbumCoverSignature = %q, want %q", got, want)
	}
	body := []byte{0, 1, 2, 255}
	if got, want := SignatureAndroid(params, body), ref(saltAndroid, serialized, string(body), saltAndroid); got != want {
		t.Fatalf("SignatureAndroid = %q, want %q", got, want)
	}

	hash := "0123456789abcdef0123456789abcdef"
	if got, want := TrackerKey(hash, "mid", 42), ref(hash+trackerSalt+"mid"+strconv.FormatUint(42, 10)); got != want {
		t.Fatalf("TrackerKey = %q, want %q", got, want)
	}
	if got, want := CloudKey(hash), ref(cloudPrefix+hash+cloudSalt); got != want {
		t.Fatalf("CloudKey = %q, want %q", got, want)
	}
}
