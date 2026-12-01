// 协议加解密底座，逐函数对齐 EchoMusicNext crates/echo-api/src/util/crypto.rs。
// 只用标准库：AES/MD5/RSA(math/big)/base64。seed 一律 crypto/rand 真随机，
// 不用固定值；解密结果与 seed 绝不进入日志/ApiError。
package apiutil

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	"probe/apierr"
)

// LITE_PUBLIC_KEY 对齐 crypto.rs:9：RFC PEM 换行的静态协议公钥（PKCS#1 v1.5 与 raw RSA 共用）。
const LITE_PUBLIC_KEY = "-----BEGIN PUBLIC KEY-----\nMIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDECi0Np2UR87scwrvTr72L6oO0\n1rBbbBPriSDFPxr3Z5syug0O24QyQO8bg27+0+4kBzTBTBOZ/WWU0WryL1JSXRTX\nLgFVxtzIY41Pe7lPOgsfTCn5kZcvKhYKJesKnnJDNr5/abvTGf+rHG3YRwsCHcQ0\n8/q6ifSioBszvb3QiwIDAQAB\n-----END PUBLIC KEY-----\n"

// h5Modulus 对齐 crypto.rs:23-32：H5 RSA 的独立模数（1024-bit）。
const h5ModulusHex = "B1B1EC76A1BBDBF0D18E8CD9A87E53FA3881E2F004C67C9DDA2CA677DBEFA3D61" +
	"DF8463FE12D84FF4B4699E02C9D41CAB917F5A8FB9E35580C4BDF97763A0420A4" +
	"76295D763EE10174E6F9EBF7DF8A77BA5B20CDA4EE705DEF5BBA3C88567B9656E" +
	"52C9CD5CD95CA735FF2D25F762B133273EEEB7B4F3EA8B6DA29040F3B67CD"

// ---------------- 基础原语 ----------------

// md5Hex 返回 md5(data) 的小写 hex（对齐 crypto.rs 中 format!("{:x}", Md5::digest(...))）。
func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

// randomSeed 生成 8 字节真随机 seed 的 16 字符小写 hex（crypto.rs:45-48/107-110 等）。
func randomSeed() (string, error) {
	var entropy [8]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", apierr.New("internal", "无法生成协议随机数")
	}
	return hex.EncodeToString(entropy[:]), nil
}

// Aes256Hex 对齐 crypto.rs:220-228：AES-256-CBC + PKCS#7，输出小写 hex。
// key/iv 直接来自调用方（通常是 md5(seed) 的 ascii hex 与其 [16:] 后缀）。
func Aes256Hex(plaintext, key, iv []byte) (string, error) {
	return cbcEncryptHex(plaintext, key, iv, 32)
}

// Aes128Bytes 对齐 crypto.rs:340-347：AES-128-CBC + PKCS#7 的原始字节输出。
func Aes128Bytes(plaintext, key, iv []byte) ([]byte, error) {
	return cbcEncrypt(plaintext, key, iv, 16)
}

func cbcEncryptHex(plaintext, key, iv []byte, keyLen int) (string, error) {
	out, err := cbcEncrypt(plaintext, key, iv, keyLen)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(out), nil
}

func cbcEncrypt(plaintext, key, iv []byte, keyLen int) ([]byte, error) {
	if len(key) != keyLen || len(iv) != aes.BlockSize {
		return nil, apierr.New("internal", "协议 AES 参数无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, apierr.New("internal", "协议 AES 参数无效")
	}
	padded := pkcs7Pad(plaintext, aes.BlockSize)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return out, nil
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	padding := blockSize - len(data)%blockSize
	out := make([]byte, len(data)+padding)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(padding)
	}
	return out
}

func cbcDecrypt(ciphertext, key, iv []byte, keyLen int) ([]byte, error) {
	if len(key) != keyLen || len(iv) != aes.BlockSize || len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, apierr.Decode()
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, apierr.Decode()
	}
	out := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, ciphertext)
	return pkcs7Unpad(out)
}

func pkcs7Unpad(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, apierr.Decode()
	}
	padding := int(data[len(data)-1])
	if padding <= 0 || padding > aes.BlockSize || padding > len(data) {
		return nil, apierr.Decode()
	}
	for _, b := range data[len(data)-padding:] {
		if int(b) != padding {
			return nil, apierr.Decode()
		}
	}
	return data[:len(data)-padding], nil
}

// unhex 对齐 crypto.rs:229-252：只接受非空的偶数长度 ascii hex。
func unhex(value string) ([]byte, error) {
	if value == "" || len(value)%2 != 0 {
		return nil, apierr.Decode()
	}
	out, err := hex.DecodeString(value)
	if err != nil {
		return nil, apierr.Decode()
	}
	return out, nil
}

// jsonBytes 对齐 serde_json::to_vec：对象键按 BTreeMap 字节序排序、无空白。
// encoding/json 默认即按 map key 排序且无缩进，HTML 转义与 serde 不同，
// 本协议向量中不含 < > &，保持默认即可；如将来含此类字符需另行处理。
func jsonBytes(value any) ([]byte, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return nil, apierr.Encoding()
	}
	return b, nil
}

// ---------------- RSA ----------------

func parseLitePublicKey() (*big.Int, *big.Int, int, error) {
	block, _ := pem.Decode([]byte(LITE_PUBLIC_KEY))
	if block == nil {
		return nil, nil, 0, apierr.Decode()
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, nil, 0, apierr.Decode()
	}
	pub, ok := parsed.(*rsa.PublicKey)
	if !ok || pub.N == nil {
		return nil, nil, 0, apierr.Decode()
	}
	return pub.N, big.NewInt(int64(pub.E)), (pub.N.BitLen() + 7) / 8, nil
}

// rsaEncryptPKCS1v15 对齐 rsa::Pkcs1v15Encrypt：EM = 0x00 0x02 PS(非零随机) 0x00 M，
// 再 m^e mod n，定长输出。大数幂用 math/big（与 rsa 库 BigUint::modpow 同语义）。
func rsaEncryptPKCS1v15(plaintext, nBytes []byte, e *big.Int, size int) ([]byte, error) {
	if len(plaintext) > size-11 {
		return nil, apierr.New("input", "RSA 明文超出协议限制")
	}
	n := new(big.Int).SetBytes(nBytes)
	em := make([]byte, size)
	em[1] = 2
	ps := em[2 : size-len(plaintext)-1]
	if _, err := rand.Read(ps); err != nil {
		return nil, apierr.New("internal", "无法生成协议随机数")
	}
	// PS 必须非零；逐字节替换为真随机非 0（对齐 rsa crate 的 OsRng 采样）。
	for i := range ps {
		for ps[i] == 0 {
			if _, err := rand.Read(ps[i : i+1]); err != nil {
				return nil, apierr.New("internal", "无法生成协议随机数")
			}
		}
	}
	em[size-len(plaintext)-1] = 0
	copy(em[size-len(plaintext):], plaintext)
	m := new(big.Int).SetBytes(em)
	c := new(big.Int).Exp(m, e, n)
	return fixedWidth(c.Bytes(), size), nil
}

// userPortraitRaw 对齐 crypto.rs:80-102：LITE_PUBLIC_KEY 裸 RSA（右侧补零），
// 输出大写 hex，定长 key.size() 字节。
func userPortraitRaw(plaintext []byte) (string, error) {
	n, e, size, err := parseLitePublicKey()
	if err != nil {
		return "", apierr.New("internal", "无法加载协议公钥")
	}
	if len(plaintext) > size {
		return "", apierr.New("input", "账号凭证长度超出协议限制")
	}
	padded := make([]byte, size)
	copy(padded, plaintext) // 左侧是明文，右侧补零
	m := new(big.Int).SetBytes(padded)
	c := new(big.Int).Exp(m, e, n)
	return strings.ToUpper(hex.EncodeToString(fixedWidth(c.Bytes(), size))), nil
}

// h5RSA 对齐 crypto.rs:13-40：反转明文字节填入 padding[0..]，
// padding[len]=0, padding[126]=2, padding[127]=0；BigUint::from_bytes_le(modpow(e,modulus))
// 后按 256 宽 hex 左补 0 输出。padding 须为非零字节数组。
func h5RSA(plaintext []byte, padding [128]byte) (string, error) {
	if len(plaintext) > 117 {
		return "", apierr.New("input", "H5请求参数长度超出协议限制")
	}
	for _, b := range padding {
		if b == 0 {
			return "", apierr.New("input", "H5 随机数填充不得为零")
		}
	}
	buf := padding
	for i, b := range plaintext {
		buf[len(plaintext)-1-i] = b // iter().rev() 写入 padding 前段
	}
	buf[len(plaintext)] = 0
	buf[126] = 2
	buf[127] = 0
	modulus, ok := new(big.Int).SetString(h5ModulusHex, 16)
	if !ok {
		return "", apierr.Encoding()
	}
	b := new(big.Int).SetBytes(reverseBytes(buf[:])) // from_bytes_le
	c := new(big.Int).Exp(b, big.NewInt(65537), modulus)
	return hexLeftPad(c.Text(16), 256), nil
}

func reverseBytes(in []byte) []byte {
	out := make([]byte, len(in))
	for i, b := range in {
		out[len(in)-1-i] = b
	}
	return out
}

func fixedWidth(b []byte, size int) []byte {
	if len(b) >= size {
		return b[len(b)-size:]
	}
	out := make([]byte, size)
	copy(out[size-len(b):], b)
	return out
}

func hexLeftPad(s string, width int) string {
	if len(s) < width {
		return strings.Repeat("0", width-len(s)) + s
	}
	return s
}

// ---------------- 信封（envelope）----------------

// H5ParameterEnvelope 对齐 crypto.rs:41-67。
func H5ParameterEnvelope(plaintext []byte, timestampMS uint64) (pk, encrypted string, err error) {
	seed, err := randomSeed()
	if err != nil {
		return "", "", err
	}
	key := md5Hex([]byte(seed))
	encrypted, err = Aes256Hex(plaintext, []byte(key), []byte(key[16:]))
	if err != nil {
		return "", "", err
	}
	public, err := jsonBytes(map[string]any{"clienttime": strconv.FormatUint(timestampMS, 10), "key": seed})
	if err != nil {
		return "", "", err
	}
	var padding [128]byte
	if _, err := rand.Read(padding[:]); err != nil {
		return "", "", apierr.New("internal", "无法生成协议随机数")
	}
	for i := range padding {
		for padding[i] == 0 {
			if _, err := rand.Read(padding[i : i+1]); err != nil {
				return "", "", apierr.New("internal", "无法生成协议随机数")
			}
		}
	}
	pk, err = h5RSA(public, padding)
	return pk, encrypted, err
}

// LitePKCS1Base64 对齐 crypto.rs:70-76：LITE_PUBLIC_KEY + PKCS#1 v1.5 + base64。
func LitePKCS1Base64(plaintext []byte) (string, error) {
	n, e, size, err := parseLitePublicKey()
	if err != nil {
		return "", apierr.Decode()
	}
	out, err := rsaEncryptPKCS1v15(plaintext, n.Bytes(), e, size)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out), nil
}

// UserPortrait 对齐 crypto.rs:80-102（裸 RSA + 右侧补零 + 大写定长 hex）。
func UserPortrait(plaintext []byte) (string, error) { return userPortraitRaw(plaintext) }

// parameterEnvelopeWithSeed 对齐 crypto.rs:179-201。
func parameterEnvelopeWithSeed(value any, seed string, timestampMS uint64, withTime bool) (pk, params string, err error) {
	key := md5Hex([]byte(seed))
	plain, err := jsonBytes(value)
	if err != nil {
		return "", "", err
	}
	hexCipher, err := Aes256Hex(plain, []byte(key), []byte(key[16:]))
	if err != nil {
		return "", "", err
	}
	var public any
	if withTime {
		public = map[string]any{"clienttime_ms": timestampMS, "key": seed}
	} else {
		public = map[string]any{"key": seed}
	}
	publicBytes, err := jsonBytes(public)
	if err != nil {
		return "", "", err
	}
	pk, err = userPortraitRaw(publicBytes)
	if err != nil {
		return "", "", err
	}
	if !withTime {
		pk = strings.ToLower(pk)
	}
	return pk, hexCipher, nil
}

// VerificationEnvelope 对齐 crypto.rs:106-111：AES-256 信封 + 裸 RSA portrait（小写 hex）。
func VerificationEnvelope(value any) (string, string, error) {
	seed, err := randomSeed()
	if err != nil {
		return "", "", err
	}
	return parameterEnvelopeWithSeed(value, seed, 0, false)
}

// LoginEnvelope 对齐 crypto.rs:115-123：AES-256 信封 + 带 clienttime_ms 的裸 RSA portrait。
func LoginEnvelope(value any, timestampMS uint64) (string, string, error) {
	seed, err := randomSeed()
	if err != nil {
		return "", "", err
	}
	return parameterEnvelopeWithSeed(value, seed, timestampMS, true)
}

// PreferenceEnvelope 对齐 crypto.rs:127-149：token 加密 + PKCS#1 v1.5（秒级字符串 clienttime）。
func PreferenceEnvelope(token string, seconds uint64) (string, string, error) {
	seed, err := randomSeed()
	if err != nil {
		return "", "", err
	}
	key := md5Hex([]byte(seed))
	plain, err := jsonBytes(map[string]any{"token": token})
	if err != nil {
		return "", "", err
	}
	encrypted, err := Aes256Hex(plain, []byte(key), []byte(key[16:]))
	if err != nil {
		return "", "", err
	}
	public, err := jsonBytes(map[string]any{"key": seed, "clienttime": strconv.FormatUint(seconds, 10)})
	if err != nil {
		return "", "", err
	}
	n, e, size, err := parseLitePublicKey()
	if err != nil {
		return "", "", apierr.Decode()
	}
	portrait, err := rsaEncryptPKCS1v15(public, n.Bytes(), e, size)
	if err != nil {
		return "", "", apierr.New("internal", "无法编码偏好设置 portrait")
	}
	return hex.EncodeToString(portrait), encrypted, nil
}

// ArtistFollowEnvelope 对齐 crypto.rs:152-174：值 + 整数秒 clienttime，PKCS#1 v1.5。
func ArtistFollowEnvelope(value any, seconds uint64) (string, string, error) {
	seed, err := randomSeed()
	if err != nil {
		return "", "", err
	}
	key := md5Hex([]byte(seed))
	plain, err := jsonBytes(value)
	if err != nil {
		return "", "", err
	}
	encrypted, err := Aes256Hex(plain, []byte(key), []byte(key[16:]))
	if err != nil {
		return "", "", err
	}
	public, err := jsonBytes(map[string]any{"clienttime": seconds, "key": seed})
	if err != nil {
		return "", "", err
	}
	n, e, size, err := parseLitePublicKey()
	if err != nil {
		return "", "", apierr.Decode()
	}
	portrait, err := rsaEncryptPKCS1v15(public, n.Bytes(), e, size)
	if err != nil {
		return "", "", err
	}
	return hex.EncodeToString(portrait), encrypted, nil
}

// ParameterEnvelope 对齐 crypto.rs:203-209：seed 必须在本次请求解密前保留，禁止日志/序列化。
type ParameterEnvelope struct {
	PK     string
	Params string
	Seed   string
}

// LoginParameterEnvelope 对齐 crypto.rs:210-219。
func LoginParameterEnvelope(value any, timestampMS uint64) (*ParameterEnvelope, error) {
	seed, err := randomSeed()
	if err != nil {
		return nil, err
	}
	pk, params, err := parameterEnvelopeWithSeed(value, seed, timestampMS, true)
	if err != nil {
		return nil, err
	}
	return &ParameterEnvelope{PK: pk, Params: params, Seed: seed}, nil
}

// DecryptCredentials 对齐 crypto.rs:253-263：AES-256-CBC + PKCS#7 解密凭据。
func DecryptCredentials(ciphertext, seed string) ([]byte, error) {
	key := md5Hex([]byte(seed))
	buf, err := unhex(ciphertext)
	if err != nil {
		return nil, err
	}
	return cbcDecrypt(buf, []byte(key), []byte(key[16:]), 32)
}

// DecodeLoginCredentials 对齐 crypto.rs:266-281：尽量解 JSON，失败退回原始 UTF-8 字符串；
// 只接受 object/string，绝不记录解密材料。
func DecodeLoginCredentials(ciphertext, seed string) (any, error) {
	plain, err := DecryptCredentials(ciphertext, seed)
	if err != nil {
		return nil, err
	}
	// 用 json.Number 解码：默认的 float64 会让大整数（userid、t_expire_time）
	// 丢精度，且 jsonutil.Unsigned 不接受 float64，导致字段静默变 nil。
	// 上游 serde_json::Value 保留整数原样，这里与之对齐。
	var value any
	dec := json.NewDecoder(bytes.NewReader(plain))
	dec.UseNumber()
	if dec.Decode(&value) != nil {
		text := string(plain)
		if !utf8.Valid(plain) {
			return nil, apierr.Decode()
		}
		value = text
	}
	switch value.(type) {
	case map[string]any, string:
		return value, nil
	default:
		return nil, apierr.Decode()
	}
}

// PlaylistEnvelope 对齐 crypto.rs:284-389：云歌单 AES-128-CBC + PKCS#1 v1.5 信封。
type PlaylistEnvelope struct {
	Portrait string
	Body     []byte
	Seed     string
}

// NewPlaylistEnvelope 对齐 crypto.rs:290-301：6 字符 [0-9a-zA-Z] 真随机 seed。
func NewPlaylistEnvelope(value any, userID uint64, token string) (*PlaylistEnvelope, error) {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	seed, err := randomAlphabetSeed(6, alphabet, 248)
	if err != nil {
		return nil, err
	}
	return playlistEnvelopeWithSeed(value, userID, token, seed)
}

// NewRegistrationEnvelope 对齐 crypto.rs:303-314：小写 [0-9a-z] seed。
func NewRegistrationEnvelope(value any) (*PlaylistEnvelope, error) {
	seed, err := randomAlphabetSeed(6, "0123456789abcdefghijklmnopqrstuvwxyz", 252)
	if err != nil {
		return nil, err
	}
	plain, err := jsonBytes(value)
	if err != nil {
		return nil, err
	}
	return playlistEnvelopeSerialized(plain, 0, "", seed)
}

// PlaylistEnvelopeWithSeed 供测试/确定性向量使用（对齐 crypto.rs:436 的 with_seed）。
func PlaylistEnvelopeWithSeed(value any, userID uint64, token, seed string) (*PlaylistEnvelope, error) {
	plain, err := jsonBytes(value)
	if err != nil {
		return nil, err
	}
	return playlistEnvelopeSerialized(plain, userID, token, seed)
}

func randomAlphabetSeed(length int, alphabet string, threshold byte) (string, error) {
	var b strings.Builder
	for b.Len() < length {
		var one [1]byte
		if _, err := rand.Read(one[:]); err != nil {
			return "", apierr.New("internal", "无法生成协议随机数")
		}
		if one[0] < threshold {
			b.WriteByte(alphabet[int(one[0])%len(alphabet)])
		}
	}
	return b.String(), nil
}

func playlistEnvelopeWithSeed(value any, userID uint64, token, seed string) (*PlaylistEnvelope, error) {
	plain, err := jsonBytes(value)
	if err != nil {
		return nil, err
	}
	return playlistEnvelopeSerialized(plain, userID, token, seed)
}

func playlistEnvelopeSerialized(plain []byte, userID uint64, token, seed string) (*PlaylistEnvelope, error) {
	hash := md5Hex([]byte(seed))
	body, err := Aes128Bytes(plain, []byte(hash[:16]), []byte(hash[16:]))
	if err != nil {
		return nil, err
	}
	n, e, size, err := parseLitePublicKey()
	if err != nil {
		return nil, apierr.Decode()
	}
	public, err := jsonBytes(map[string]any{"aes": seed, "uid": userID, "token": token})
	if err != nil {
		return nil, err
	}
	portrait, err := rsaEncryptPKCS1v15(public, n.Bytes(), e, size)
	if err != nil {
		return nil, apierr.New("internal", "无法编码注册 portrait")
	}
	return &PlaylistEnvelope{
		Portrait: hex.EncodeToString(portrait),
		Body:     body,
		Seed:     seed,
	}, nil
}

// Base64Body 对齐 crypto.rs:374-376。
func (p *PlaylistEnvelope) Base64Body() []byte {
	return []byte(base64.StdEncoding.EncodeToString(p.Body))
}

// Decrypt 对齐 crypto.rs:377-388。
func (p *PlaylistEnvelope) Decrypt(bytes []byte) ([]byte, error) {
	hash := md5Hex([]byte(p.Seed))
	return cbcDecrypt(bytes, []byte(hash[:16]), []byte(hash[16:]), 16)
}

// ---------------- 待确认（M1 第一刀未用到，留给后续端点线）----------------
// - h5_parameter_envelope 的 padding 采样细节（crypto.rs:60-65：while byte==0 重抽）
//   已实现；但 H5 端点的完整请求编排属于后续 M5/M2 线。
// - 所有函数的错误 kind/message 都对齐 crypto.rs，但上游 error.rs 的 message 文案
//   在个别分支（如 "Cannot load static protocol public key: {error}"）会拼入错误串；
//   本移植为遵守「错误不泄露协议细节」纪律，统一用中性文案，不拼底层错误。
//   若后续测试要求逐字 message，依 crypto.rs:81-85 调整（待确认）。

// Aes256Encrypt 是 Aes256Hex 的原始字节版本（AES-256-CBC + PKCS#7），key 32 字节、iv 16 字节。
func Aes256Encrypt(plaintext, key, iv []byte) ([]byte, error) {
	return cbcEncrypt(plaintext, key, iv, 32)
}

// Aes256Decrypt 对应 Aes256Encrypt 的解密。
func Aes256Decrypt(ciphertext, key, iv []byte) ([]byte, error) {
	return cbcDecrypt(ciphertext, key, iv, 32)
}
