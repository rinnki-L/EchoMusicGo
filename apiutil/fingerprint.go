// SID/EDT 协议指纹生成，逐行对齐 EchoMusicNext
// crates/echo-api/src/util/generate_simulate.rs:1-123（470c938）。
//
// 指纹是本地随机采样生成的会话材料，不是服务端签发的凭证：SID/EDT/AES key
// 一律不进日志、不进 ApiError（generate_simulate.rs:1-2 明示 Do not log
// fingerprint material）。
//
// 依赖方向：apiutil 不 import api/domain/ui/player。
package apiutil

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"probe/apierr"
)

// verificationPublicKeyPEM 从上游 util/verification-public-key.pem 只读复制
// （470c938，sha256 a4afb63b…09853a，逐字节相同），对应
// generate_simulate.rs:115 的 include_str!("verification-public-key.pem")。
// 这是公开验证公钥（非私密凭证），但同样不写进日志/错误信息。
//
//go:embed verification-public-key.pem
var verificationPublicKeyPEM []byte

// fingerprintIV 对齐 generate_simulate.rs:114：EDT 的 AES-128-CBC 固定 IV
// （16 字节 ASCII，协议常量，不展开、不替换）。
const fingerprintIV = "kugousecurity123"

// Fingerprint 对齐 generate_simulate.rs:30-33：提交 verify_user_info 的 SID/EDT。
// 无 String/JSON 渲染入口，避免被日志直接带出。
type Fingerprint struct {
	SID string
	EDT string
}

// GenerateFingerprint 对齐 generate_simulate.rs:34-123：用 crypto/rand 与系统
// 时钟生成一次指纹。edt = base64(AES-128-CBC-PKCS7)，sid = base64(RSA-OAEP-SHA256(key))。
func GenerateFingerprint(id Identity) (Fingerprint, error) {
	return generateFingerprint(id, rand.Reader, time.Now)
}

// fingerprintSource 对齐 upstream 的 OsRng 采样：next_u32/next_u64 取 4/8 字节
// 后按 little-endian 解释（rand_core 的 RngCore 默认实现），fill 直接取样。
type fingerprintSource struct{ src io.Reader }

func (s fingerprintSource) bytes(n int) ([]byte, error) {
	out := make([]byte, n)
	if _, err := io.ReadFull(s.src, out); err != nil {
		return nil, apierr.New(apierr.KindInternal, "无法生成协议随机数")
	}
	return out, nil
}

func (s fingerprintSource) nextU32() (uint32, error) {
	b, err := s.bytes(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

func (s fingerprintSource) nextU64() (uint64, error) {
	b, err := s.bytes(8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b), nil
}

// randomBetween 对齐 generate_simulate.rs:13-15：
// min + OsRng.next_u32() % (max - min + 1)。
func randomBetween(r fingerprintSource, min, max uint32) (uint32, error) {
	n, err := r.nextU32()
	if err != nil {
		return 0, err
	}
	return min + n%(max-min+1), nil
}

// jitter 对齐 generate_simulate.rs:16-18：
// (OsRng.next_u32() as f64 / u32::MAX as f64 - 0.5) * scale。
func jitter(r fingerprintSource, scale float64) (float64, error) {
	n, err := r.nextU32()
	if err != nil {
		return 0, err
	}
	return (float64(n)/float64(math.MaxUint32) - 0.5) * scale, nil
}

// formatCoordinate 对齐 Rust f64 的 Display：整数值不带小数点/指数。
func formatCoordinate(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// generateFingerprint 对齐 generate_simulate.rs:34-123；rng/now 只为测试注入，
// 生产入口见 GenerateFingerprint。
func generateFingerprint(id Identity, rng io.Reader, now func() time.Time) (Fingerprint, error) {
	src := fingerprintSource{src: rng}

	// generate_simulate.rs:35-36：sentinel 是 u32::MAX 减去 0..=19 的随机偏移。
	offset, err := randomBetween(src, 0, 19)
	if err != nil {
		return Fingerprint{}, err
	}
	sentinel := math.MaxUint32 - offset
	events := []string{fmt.Sprintf("5,0,0:5,%d,0:5,0,0:5,%d,0", sentinel, sentinel)}

	// generate_simulate.rs:37-47：一条 750x500 的按键事件 + 3 条间隔事件。
	elapsed, err := randomBetween(src, 5, 20)
	if err != nil {
		return Fingerprint{}, err
	}
	index := uint32(0)
	events = append(events, fmt.Sprintf("6,%d,%d,750,500:6,%d,%d,750,500", elapsed, index, sentinel, index))
	index++
	for i := 0; i < 3; i++ {
		gap, err := randomBetween(src, 80, 600)
		if err != nil {
			return Fingerprint{}, err
		}
		elapsed += gap
		events = append(events, fmt.Sprintf("5,%d,%d:5,%d,%d", elapsed, index, sentinel, index))
		index++
	}

	// generate_simulate.rs:48-87：30..=60 个点的三次贝塞尔轨迹 + 抖动。
	points, err := randomBetween(src, 30, 60)
	if err != nil {
		return Fingerprint{}, err
	}
	sx, err := randomBetween(src, 200, 600)
	if err != nil {
		return Fingerprint{}, err
	}
	sy, err := randomBetween(src, 200, 500)
	if err != nil {
		return Fingerprint{}, err
	}
	ex, err := randomBetween(src, 500, 700)
	if err != nil {
		return Fingerprint{}, err
	}
	ey, err := randomBetween(src, 80, 150)
	if err != nil {
		return Fingerprint{}, err
	}
	fSX, fSY := float64(sx), float64(sy)
	fEX, fEY := float64(ex), float64(ey)

	j1, err := jitter(src, 160.0)
	if err != nil {
		return Fingerprint{}, err
	}
	j2, err := jitter(src, 120.0)
	if err != nil {
		return Fingerprint{}, err
	}
	c1x := fSX + (fEX-fSX)*0.3 + j1
	c1y := fSY + (fEY-fSY)*0.2 + j2

	j3, err := jitter(src, 120.0)
	if err != nil {
		return Fingerprint{}, err
	}
	j4, err := jitter(src, 80.0)
	if err != nil {
		return Fingerprint{}, err
	}
	c2x := fSX + (fEX-fSX)*0.7 + j3
	c2y := fSY + (fEY-fSY)*0.8 + j4

	for i := uint32(0); i <= points; i++ {
		t := float64(i) / float64(points)
		u := 1.0 - t
		scale := math.Max(3.0-t*2.5, 0.5)
		jx, err := jitter(src, scale)
		if err != nil {
			return Fingerprint{}, err
		}
		jy, err := jitter(src, scale)
		if err != nil {
			return Fingerprint{}, err
		}
		// Rust f64::round 与 math.Round 同为「.5 远离零」。
		x := math.Round(u*u*u*fSX + 3.0*u*u*t*c1x + 3.0*u*t*t*c2x + t*t*t*fEX + jx)
		y := math.Round(u*u*u*fSY + 3.0*u*u*t*c1y + 3.0*u*t*t*c2y + t*t*t*fEY + jy)
		gap, err := randomBetween(src, 8, 50)
		if err != nil {
			return Fingerprint{}, err
		}
		elapsed += gap
		subindex := i % 2
		events = append(events, fmt.Sprintf("3,%d,%d,%s,%s:3,%d,%d,%s,%s",
			elapsed, subindex, formatCoordinate(x), formatCoordinate(y),
			sentinel, subindex, formatCoordinate(x), formatCoordinate(y)))
		if i > 0 && i%12 == 0 {
			extra, err := randomBetween(src, 20, 60)
			if err != nil {
				return Fingerprint{}, err
			}
			elapsed += extra
			events = append(events, fmt.Sprintf("5,%d,%d:5,%d,%d", elapsed, index, sentinel, index))
			index++
		}
	}

	// generate_simulate.rs:88-93：收尾轨迹点（抖动后取整），第二段用原始终点。
	tail, err := randomBetween(src, 5, 30)
	if err != nil {
		return Fingerprint{}, err
	}
	elapsed += tail
	tx, err := jitter(src, 10.0)
	if err != nil {
		return Fingerprint{}, err
	}
	ty, err := jitter(src, 10.0)
	if err != nil {
		return Fingerprint{}, err
	}
	events = append(events, fmt.Sprintf("3,%d,1,%s,%s:3,%d,1,%s,%s",
		elapsed, formatCoordinate(math.Round(fEX+tx)), formatCoordinate(math.Round(fEY+ty)),
		sentinel, formatCoordinate(fEX), formatCoordinate(fEY)))

	// generate_simulate.rs:94-98：render_fingerprint 为空时取随机 64 位十进制。
	fingerprint := id.RenderFingerprint
	if fingerprint == "" {
		value, err := src.nextU64()
		if err != nil {
			return Fingerprint{}, err
		}
		fingerprint = strconv.FormatUint(value, 10)
	}

	// generate_simulate.rs:99-109：毫秒时间戳；时钟早于 epoch 视为 clock 错误。
	millis := now().UnixMilli()
	if millis < 0 {
		return Fingerprint{}, apierr.New(apierr.KindClock, "系统时钟无效")
	}
	plaintext := fmt.Sprintf("mid=%s;userid=%d;dfid=%s;webgl=%s;webdriver=0;ts=%d;data=%s",
		id.MID, id.UserID, id.DFID, fingerprint, millis, strings.Join(events, ":"))

	// generate_simulate.rs:110-114：16 字节随机熵 → md5 hex 的前 16 个 ASCII 字节作 AES key。
	entropy, err := src.bytes(16)
	if err != nil {
		return Fingerprint{}, err
	}
	sum := md5.Sum(entropy)
	key := []byte(hex.EncodeToString(sum[:]))[:16]
	ciphertext, err := Aes128Bytes([]byte(plaintext), key, []byte(fingerprintIV))
	if err != nil {
		return Fingerprint{}, err
	}

	// generate_simulate.rs:115-121：用验证公钥把 AES key 装进 RSA-OAEP-SHA256。
	publicKey, err := parseVerificationPublicKey()
	if err != nil {
		return Fingerprint{}, err
	}
	sealed, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, publicKey, key, nil)
	if err != nil {
		return Fingerprint{}, apierr.New(apierr.KindInternal, "无法加密指纹密钥")
	}
	return Fingerprint{
		SID: base64.StdEncoding.EncodeToString(sealed),
		EDT: base64.StdEncoding.EncodeToString(ciphertext),
	}, nil
}

// parseVerificationPublicKey 对齐 generate_simulate.rs:115-116 的
// RsaPublicKey::from_public_key_pem：解析 SPKI PEM。
func parseVerificationPublicKey() (*rsa.PublicKey, error) {
	block, _ := pem.Decode(verificationPublicKeyPEM)
	if block == nil {
		return nil, apierr.New(apierr.KindInternal, "无法加载验证公钥")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, apierr.New(apierr.KindInternal, "无法加载验证公钥")
	}
	public, ok := parsed.(*rsa.PublicKey)
	if !ok || public.N == nil {
		return nil, apierr.New(apierr.KindInternal, "无法加载验证公钥")
	}
	return public, nil
}
