package apiutil

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// 防的回归：AES 加解密/去填充的块大小、key 长度校验被放宽，或解密失败被吞。
func TestAESSymmetricRoundTrips(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	iv := []byte("0123456789abcdef")
	plain := []byte("hello 中文")
	enc, err := Aes256Encrypt(plain, key, iv)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Aes256Decrypt(enc, key, iv)
	if err != nil || string(got) != string(plain) {
		t.Fatalf("round trip=%q,%v", got, err)
	}
	hexCipher, err := Aes256Hex(plain, key, iv)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := unhex(hexCipher)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := cbcDecrypt(raw, key, iv, 32); err != nil || string(got) != string(plain) {
		t.Fatalf("hex round trip=%q,%v", got, err)
	}
	if _, err := Aes256Encrypt(plain, key[:16], iv); err == nil {
		t.Fatal("AES-256 短 key 应报错")
	}
	if _, err := Aes256Encrypt(plain, key, iv[:8]); err == nil {
		t.Fatal("短 IV 应报错")
	}
	if _, err := unhex(hexCipher[:len(hexCipher)-1]); err == nil {
		t.Fatal("奇数长度 hex 应报错")
	}
	if _, err := pkcs7Unpad([]byte{1, 2, 0}); err == nil {
		t.Fatal("零填充应报错")
	}
}

// 防的回归：云歌单信封的 seed/body/portrait 关系被改坏，导致真实请求无法解密。
func TestPlaylistEnvelopeRoundTrip(t *testing.T) {
	const seed = "abc123"
	value := map[string]any{"ctype": 2, "data": []any{map[string]any{"obj_id": 42}}}
	env, err := PlaylistEnvelopeWithSeed(value, 7, "tok", seed)
	if err != nil {
		t.Fatal(err)
	}
	if env.Seed != seed || len(env.Portrait) != 256 || strings.ToLower(env.Portrait) != env.Portrait {
		t.Fatalf("envelope shape: seed=%q portrait=%d", env.Seed, len(env.Portrait))
	}
	plain, err := env.Decrypt(env.Body)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(value)
	if string(plain) != string(want) {
		t.Fatalf("plain=%s want=%s", plain, want)
	}
	decoded, err := base64.StdEncoding.DecodeString(string(env.Base64Body()))
	if err != nil || string(decoded) != string(env.Body) {
		t.Fatalf("Base64Body 不一致: %v", err)
	}

	randomEnv, err := NewPlaylistEnvelope(value, 7, "tok")
	if err != nil || len(randomEnv.Seed) != 6 {
		t.Fatalf("NewPlaylistEnvelope=%+v,%v", randomEnv, err)
	}
	regEnv, err := NewRegistrationEnvelope(value)
	if err != nil || len(regEnv.Seed) != 6 {
		t.Fatalf("NewRegistrationEnvelope=%+v,%v", regEnv, err)
	}
}

// 防的回归：登录凭据解密丢大整数精度，或把非 JSON 明文当失败。
func TestDecryptAndDecodeCredentials(t *testing.T) {
	const seed = "0123456789abcdef"
	key := md5Hex([]byte(seed))
	plain := []byte(`{"userid":18446744073709551615,"nickname":"x"}`)
	cipher, err := Aes256Hex(plain, []byte(key), []byte(key[16:]))
	if err != nil {
		t.Fatal(err)
	}
	value, err := DecodeLoginCredentials(cipher, seed)
	if err != nil {
		t.Fatal(err)
	}
	obj, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("value=%T", value)
	}
	num, ok := obj["userid"].(json.Number)
	if !ok || num.String() != "18446744073709551615" {
		t.Fatalf("大整数丢精度: %#v", obj["userid"])
	}

	textPlain := []byte("plain text")
	textCipher, err := Aes256Hex(textPlain, []byte(key), []byte(key[16:]))
	if err != nil {
		t.Fatal(err)
	}
	value, err = DecodeLoginCredentials(textCipher, seed)
	if err != nil || value != "plain text" {
		t.Fatalf("非 JSON 明文应退回字符串: %#v,%v", value, err)
	}
	if _, err := DecryptCredentials("not-hex", seed); err == nil {
		t.Fatal("非法 hex 应报错")
	}
}

// 防的回归：各信封不再产出协议要求的定长 portrait/hex params，或 H5 padding 校验被删。
func TestProtocolEnvelopeShapes(t *testing.T) {
	if pk, enc, err := VerificationEnvelope(map[string]any{"a": 1}); err != nil || len(pk) != 256 || enc == "" {
		t.Fatalf("VerificationEnvelope pk=%d enc=%d err=%v", len(pk), len(enc), err)
	}
	if pk, enc, err := LoginEnvelope(map[string]any{"a": 1}, 1700000000123); err != nil || len(pk) != 256 || enc == "" {
		t.Fatalf("LoginEnvelope pk=%d enc=%d err=%v", len(pk), len(enc), err)
	}
	if portrait, enc, err := PreferenceEnvelope("tok", 1700000000); err != nil || len(portrait) != 256 || enc == "" {
		t.Fatalf("PreferenceEnvelope=%d/%d/%v", len(portrait), len(enc), err)
	}
	if portrait, enc, err := ArtistFollowEnvelope(map[string]any{"a": 1}, 1700000000); err != nil || len(portrait) != 256 || enc == "" {
		t.Fatalf("ArtistFollowEnvelope=%d/%d/%v", len(portrait), len(enc), err)
	}
	le, err := LoginParameterEnvelope(map[string]any{"a": 1}, 1700000000123)
	if err != nil || len(le.Seed) != 16 || len(le.PK) != 256 || le.Params == "" {
		t.Fatalf("LoginParameterEnvelope=%+v,%v", le, err)
	}
	pk, enc, err := H5ParameterEnvelope([]byte(`{"a":1}`), 1700000000123)
	if err != nil || len(pk) != 256 || enc == "" {
		t.Fatalf("H5ParameterEnvelope=%d/%d/%v", len(pk), len(enc), err)
	}
	if _, err := UserPortrait(make([]byte, 129)); err == nil {
		t.Fatal("超长 portrait 明文应报错")
	}
	if _, err := LitePKCS1Base64(make([]byte, 200)); err == nil {
		t.Fatal("超长 PKCS#1 明文应报错")
	}
	if _, err := h5RSA([]byte("x"), [128]byte{}); err == nil {
		t.Fatal("全零 H5 padding 应报错")
	}
	if _, err := h5RSA(make([]byte, 118), nonzeroPadding()); err == nil {
		t.Fatal("超长 H5 明文应报错")
	}
}

func nonzeroPadding() [128]byte {
	var p [128]byte
	for i := range p {
		p[i] = 1
	}
	return p
}

// 防的回归：hex 定宽补零/字节反转工具被改坏，影响 RSA 输出长度。
func TestHexAndByteHelpers(t *testing.T) {
	if got := hexLeftPad("abc", 5); got != "00abc" {
		t.Fatalf("hexLeftPad=%q", got)
	}
	if got := hexLeftPad("abcdef", 3); got != "abcdef" {
		t.Fatalf("超宽不应截断: %q", got)
	}
	if got := reverseBytes([]byte{1, 2, 3}); string(got) != string([]byte{3, 2, 1}) {
		t.Fatalf("reverseBytes=%v", got)
	}
	if got := fixedWidth([]byte{1, 2}, 4); len(got) != 4 || got[0] != 0 || got[3] != 2 {
		t.Fatalf("fixedWidth=%v", got)
	}
	if got := fixedWidth([]byte{1, 2, 3, 4}, 2); string(got) != string([]byte{3, 4}) {
		t.Fatalf("fixedWidth 截断=%v", got)
	}
	if _, err := unhex(""); err == nil {
		t.Fatal("空 hex 应报错")
	}
	if _, err := unhex("zz"); err == nil {
		t.Fatal("非 hex 应报错")
	}
}
