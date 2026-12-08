package services

// 设备身份编排：GUID/MID 的生成规则、DFID 注册、身份快照加载与持久化。
//
// 逐字对齐上游 services/network/DeviceIdentity.cpp（470c938）：
//   - GUID = md5(UUID 字符串去花括号) 的 32 位小写 hex；
//   - MID = GUID 的 MD5 摘要按无符号 128 位十进制渲染；
//   - 未注册设备 DFID 为 "-"，MAC 固定 02:00:00:00:00:00，应用名固定；
//   - register_dev 分配 DFID 后整组身份一起持久化。
//
// 依赖方向：services → api/register_dev + apiutil + store，不碰 ui。

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"regexp"
	"strconv"

	"probe/api/register_dev"
	"probe/apierr"
	"probe/apiutil"
	"probe/store"
)

// 设备协议常量，对齐 DeviceIdentity.cpp:96-99。
const (
	deviceAppName = "EchoMusicNext"
	deviceMAC     = "02:00:00:00:00:00"
)

var guidPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// DeviceRegistrar 是设备注册的最小依赖：输入未注册的临时身份，返回 DFID。
// 真实实现见 RegisterVia；测试注入假实现，不碰网络。
type DeviceRegistrar func(ctx context.Context, temporary apiutil.Identity) (dfid string, err error)

// RegisterVia 用 register_dev 端点构造真实注册器。
func RegisterVia(client register_dev.Client) DeviceRegistrar {
	return func(ctx context.Context, temporary apiutil.Identity) (string, error) {
		device, err := register_dev.Execute(ctx, client, temporary)
		if err != nil {
			return "", err
		}
		return device.DFID, nil
	}
}

// MIDForGUID 对齐 DeviceIdentity.cpp:38-52：MD5(guid) 按无符号 128 位十进制。
func MIDForGUID(guid string) string {
	sum := md5.Sum([]byte(guid))
	return new(big.Int).SetBytes(sum[:]).String()
}

// EnsureDevice 读取持久化的设备身份；缺失或损坏时生成临时身份并落盘。
// 它不调用 register_dev：返回的 DFID 可能是 "-"（未注册），供只需设备参数的
// 端点（二维码登录等）使用；需要 DFID 时用 LoadOrRegister。
func EnsureDevice(st *store.Store) (store.Device, error) {
	if st == nil {
		return store.Device{}, fmt.Errorf("services: 缺少存储")
	}
	var device store.Device
	found, err := st.Read(store.DeviceFile, &device)
	if err != nil {
		return store.Device{}, err
	}
	// 记下读到的快照：normalize 之后若一字未变，本次请求无需落盘。
	persisted := device
	if !found {
		device = newTemporaryDevice()
	}
	// 上游 DeviceIdentity.load 只在整组快照自洽时才接受 DFID；任何字段
	// （GUID/MID/MAC/UUID/设备名/指纹）不自洽都退回未注册态，DFID 归 "-"。
	if found && !deviceRegistered(device) {
		device.DFID = "-"
	}
	device = normalizeDevice(device)
	// 只有首次创建（!found）或被 normalize 修正过才写；读到的值完全一样时
	// 直接返回，避免每次 API 请求都重复动盘。写入本身仍是临时文件 + rename。
	if found && device == persisted {
		return device, nil
	}
	if err := st.Write(store.DeviceFile, device, false); err != nil {
		return store.Device{}, err
	}
	return device, nil
}

// LoadOrRegister 读取持久化的设备身份；未注册则生成临时身份、调用注册器、
// 成功后落盘。注册失败时保留已生成的身份（GUID 不变），下次重试不用换设备。
func LoadOrRegister(ctx context.Context, st *store.Store, register DeviceRegistrar) (apiutil.Identity, error) {
	device, err := EnsureDevice(st)
	if err != nil {
		return apiutil.Identity{}, err
	}

	if deviceRegistered(device) {
		return IdentityOf(device, nil), nil
	}
	if register == nil {
		return IdentityOf(device, nil), fmt.Errorf("services: 设备未注册且没有注册器")
	}

	temp := IdentityOf(device, nil)
	dfid, err := register(ctx, temp)
	if err != nil {
		return temp, err
	}
	if dfid == "" || dfid == "-" || len(dfid) > 512 {
		return temp, fmt.Errorf("services: 设备注册未返回有效 DFID")
	}
	device.DFID = dfid
	if err := st.Write(store.DeviceFile, device, false); err != nil {
		return temp, err
	}
	return IdentityOf(device, nil), nil
}

// IdentityOf 把设备身份与可选账号凭证合成一次请求快照。
// creds 为 nil 或 UserID=0 时保持匿名态。
func IdentityOf(device store.Device, creds *store.Credentials) apiutil.Identity {
	id := apiutil.Identity{
		MID:               device.MID,
		DFID:              device.DFID,
		UUID:              device.UUID,
		GUID:              device.GUID,
		MAC:               device.MAC,
		DeviceName:        device.DeviceName,
		RenderFingerprint: device.RenderFingerprint,
	}
	if creds != nil && creds.UserID != 0 && creds.Token != "" {
		id.UserID = creds.UserID
		id.Token = creds.Token
	}
	return id
}

// LoadCredentials 读取持久化的账号凭证；不存在时 found=false。凭证文件
// 损坏时报错，不静默当成未登录（避免覆盖用户登录态）。
func LoadCredentials(st *store.Store) (store.Credentials, bool, error) {
	if st == nil {
		return store.Credentials{}, false, fmt.Errorf("services: 缺少存储")
	}
	var creds store.Credentials
	found, err := st.Read(store.CredentialsFile, &creds)
	if err != nil {
		return store.Credentials{}, false, err
	}
	return creds, found, nil
}

// Identity 读取持久化的设备与账号凭证，合成一次请求快照（复用 IdentityOf）。
// 凭证缺失或 UserID=0 时为匿名态。
func Identity(st *store.Store) (apiutil.Identity, error) {
	device, err := EnsureDevice(st)
	if err != nil {
		return apiutil.Identity{}, err
	}
	creds, found, err := LoadCredentials(st)
	if err != nil {
		return apiutil.Identity{}, err
	}
	if !found {
		return IdentityOf(device, nil), nil
	}
	return IdentityOf(device, &creds), nil
}

// identityFromStore 合成一次请求身份。原先散落在六个 service 上的 identity()
// 方法都收敛到这里：显式挡住 nil store（其余装配交给 Identity），错误只给
// 简要原因，不携带凭证、签名 query 或 URL。
func identityFromStore(st *store.Store) (apiutil.Identity, error) {
	if st == nil {
		return apiutil.Identity{}, fmt.Errorf("services: 缺少存储")
	}
	return Identity(st)
}

// authenticatedIdentity 在 identityFromStore 之上要求完整登录身份，只供账号
// 安全类端点使用；不要把 authentication 错误语义扩散到匿名可用的端点。
func authenticatedIdentity(st *store.Store) (apiutil.Identity, error) {
	id, err := identityFromStore(st)
	if err != nil {
		return apiutil.Identity{}, err
	}
	if id.UserID == 0 || id.Token == "" {
		return apiutil.Identity{}, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return id, nil
}

// newTemporaryDevice 对齐 DeviceIdentity.cpp:90-100 的 temporary()：
// 未注册身份 DFID/UUID 为 "-"，MAC 与设备名固定，渲染指纹随机 64 位十进制。
func newTemporaryDevice() store.Device {
	guid := newGUID()
	return store.Device{
		GUID:              guid,
		MID:               MIDForGUID(guid),
		DFID:              "-",
		MAC:               deviceMAC,
		UUID:              "-",
		DeviceName:        deviceAppName,
		RenderFingerprint: randomDecimal(),
	}
}

// normalizeDevice 修复缺失/陈旧字段；保留已合法的 GUID，避免每次启动换设备。
// MID 必须始终由 GUID 推导，陈旧 MID 视为损坏并重算。
func normalizeDevice(device store.Device) store.Device {
	if !guidPattern.MatchString(device.GUID) {
		device.GUID = newGUID()
	}
	if device.MID != MIDForGUID(device.GUID) {
		device.MID = MIDForGUID(device.GUID)
	}
	if device.DFID == "" {
		device.DFID = "-"
	}
	if device.MAC == "" {
		device.MAC = deviceMAC
	}
	if device.UUID == "" {
		device.UUID = "-"
	}
	if device.DeviceName == "" {
		device.DeviceName = deviceAppName
	}
	if device.RenderFingerprint == "" {
		device.RenderFingerprint = randomDecimal()
	}
	return device
}

// deviceRegistered 对齐 DeviceIdentity.cpp:113-121 的完整性校验。
func deviceRegistered(device store.Device) bool {
	return guidPattern.MatchString(device.GUID) &&
		device.MID == MIDForGUID(device.GUID) &&
		device.DFID != "" && device.DFID != "-" && len(device.DFID) <= 512 &&
		device.MAC != "" && device.UUID != "" &&
		device.DeviceName != "" && device.RenderFingerprint != ""
}

// newGUID 对齐 DeviceIdentity.cpp:13-19：UUID 字符串去花括号后取 MD5 hex。
func newGUID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// crypto/rand 失败属于不可恢复环境问题；继续用空字节会让所有设备同 GUID，
		// 这里直接 panic 比静默共享身份安全。
		panic("services: 无法生成设备 GUID")
	}
	uuid := fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
	sum := md5.Sum([]byte(uuid))
	return hex.EncodeToString(sum[:])
}

// randomDecimal 返回随机 64 位无符号十进制串（渲染指纹/设备指纹）。
func randomDecimal() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic("services: 无法生成设备指纹")
	}
	return strconv.FormatUint(binary.BigEndian.Uint64(raw[:]), 10)
}
