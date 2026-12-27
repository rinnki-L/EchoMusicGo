package videokit

import (
	"crypto/md5"
	"encoding/hex"
	"strconv"
	"testing"

	"probe/apiutil"
)

func TestRandomTHashInRange(t *testing.T) {
	for i := 0; i < 20; i++ {
		s, err := RandomTHash()
		if err != nil {
			t.Fatal(err)
		}
		n, err := strconv.ParseUint(s, 10, 32)
		if err != nil || n >= 0x0fffffff {
			t.Fatalf("THash=%q 超范围", s)
		}
	}
}

func TestCollectParams(t *testing.T) {
	id := apiutil.Identity{MID: "mid", DFID: "dfid"}
	got := CollectParams(id, 1700000000, "PORTRAIT")
	want := map[string]string{
		"clienttime": "1700000000",
		"mid":        "mid",
		"dfid":       "dfid",
		"clientver":  "11440",
		"appid":      "3116",
		"p":          "PORTRAIT",
		"key":        apiutil.TimestampKey(1700000000),
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("param %s=%q，期望 %q", k, got[k], v)
		}
	}
}

func TestUpperASCII(t *testing.T) {
	if got := UpperASCII("ab12Cd-x"); got != "AB12CD-X" {
		t.Fatalf("UpperASCII=%q", got)
	}
}

func TestDecryptResponse(t *testing.T) {
	envelope, err := apiutil.PlaylistEnvelopeWithSeed(map[string]any{"x": 1}, 1, "t", "Ab12Cd")
	if err != nil {
		t.Fatal(err)
	}
	// 明文直通。
	plain := []byte(`{"status":1,"error_code":0}`)
	if got, err := DecryptResponse(envelope, plain); err != nil || string(got) != string(plain) {
		t.Fatalf("明文直通失败: %q,%v", got, err)
	}
	// 加密响应：与信封同一 seed 派生 key/iv（md5(seed) 的 ascii hex 前/后 16 字节）。
	sum := md5.Sum([]byte(envelope.Seed))
	hash := hex.EncodeToString(sum[:])
	ciphertext, err := apiutil.Aes128Bytes(plain, []byte(hash[:16]), []byte(hash[16:]))
	if err != nil {
		t.Fatal(err)
	}
	got, derr := DecryptResponse(envelope, ciphertext)
	if derr != nil || string(got) != string(plain) {
		t.Fatalf("加密往返失败: %q,%v", got, derr)
	}
}
