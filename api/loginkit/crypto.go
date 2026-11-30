// Package loginkit 承载登录端点共享的协议 helper（不注册 operation）。
// 逐项对齐上游 util/crypto.rs、util/login_protocol.rs、util/cloudlist.rs；
// apiutil 已提供底层 AES/RSA/信封能力，这里只组合出端点层需要的 proof 与授权解码。
package loginkit

import (
	"fmt"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

// 协议 proof 常量，对齐 module/login_token.rs:115-120 与 util/login_protocol.rs:11-24。
const (
	LiteKey     = "c24f74ca2820225badc01946dba4fdf7"
	LiteIV      = "adc01946dba4fdf7"
	LiteT1Key   = "5e4ef500e9597fe004bd09a46d8add98"
	LiteT1IV    = "04bd09a46d8add98"
	LiteT2Key   = "fd14b35e3f81af3817a20ae7adae7020"
	LiteT2IV    = "17a20ae7adae7020"
	deviceToken = "0f607264fc6318a92b9e13c65db7cd3c"
)

// T3 是固定 proof 常量（非账号刷新字段），对齐 module/login.rs:191。
const T3 = "MCwwLDAsMCwwLDAsMCwwLDA="

// Proofs 对齐 util/login_protocol.rs:6-26：login_cellphone 的 t1/t2。
// t1 = aes256_hex("|{time}", LiteT1Key, LiteT1IV)
// t2 = aes256_hex("{guid}|{deviceToken}|{mac}|{device_name}|{time}", LiteT2Key, LiteT2IV)
func Proofs(id apiutil.Identity, time uint64) (string, string, error) {
	if id.GUID == "" || id.MAC == "" || id.DeviceName == "" {
		return "", "", apierr.New(apierr.KindInput, "登录设备上下文不完整")
	}
	t1, err := apiutil.Aes256Hex([]byte(fmt.Sprintf("|%d", time)), []byte(LiteT1Key), []byte(LiteT1IV))
	if err != nil {
		return "", "", err
	}
	t2, err := aesDeviceProof(id, time)
	if err != nil {
		return "", "", err
	}
	return t1, t2, nil
}

// TokenProofs 对齐 module/login_token.rs:78-91：刷新端点的 t1/t2。
// t1 = aes256_hex("{t1}|{time}", LiteT1Key, LiteT1IV)
func TokenProofs(id apiutil.Identity, time uint64) (string, string, error) {
	t1, err := apiutil.Aes256Hex([]byte(fmt.Sprintf("%s|%d", id.T1, time)), []byte(LiteT1Key), []byte(LiteT1IV))
	if err != nil {
		return "", "", err
	}
	t2, err := aesDeviceProof(id, time)
	if err != nil {
		return "", "", err
	}
	return t1, t2, nil
}

func aesDeviceProof(id apiutil.Identity, time uint64) (string, error) {
	plain := fmt.Sprintf("%s|%s|%s|%s|%d", id.GUID, deviceToken, id.MAC, id.DeviceName, time)
	return apiutil.Aes256Hex([]byte(plain), []byte(LiteT2Key), []byte(LiteT2IV))
}

// KeyedTime 对齐 util/cloudlist.rs:51-56，复用 apiutil.TimestampKey：
// md5(secret+time) 小写 hex（原写 md5("3116"+salt+"11440"+time) 是文档错误，已按源码修正）。
func KeyedTime(time uint64) string {
	return apiutil.TimestampKey(time)
}

// DecodeSecret 对齐 module/login.rs:78-85 / login_cellphone.rs:78-85：
// secu_params 非空时用 seed 解密，否则把明文 token 当成字符串凭据。
type SecretCandidate struct {
	Token    string
	UserID   *uint64
	T1       *string
	Expiry   *uint64
	Nickname *string
	Pic      *string
}

func DecodeSecret(secuParams, plainToken, seed string) (*SecretCandidate, error) {
	if secuParams == "" {
		return &SecretCandidate{Token: plainToken}, nil
	}
	value, err := apiutil.DecodeLoginCredentials(secuParams, seed)
	if err != nil {
		return nil, apierr.Decode()
	}
	if s, ok := value.(string); ok {
		return &SecretCandidate{Token: s}, nil
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	out := &SecretCandidate{}
	if s, ok := jsonutil.Text(obj["token"]); ok {
		out.Token = s
	}
	out.UserID = jsonutil.OptionalUint(obj["userid"])
	out.T1 = jsonutil.OptionalText(obj["t1"])
	out.Expiry = jsonutil.OptionalUint(obj["t_expire_time"])
	out.Nickname = jsonutil.OptionalText(obj["nickname"])
	out.Pic = jsonutil.OptionalText(obj["pic"])
	return out, nil
}

// AccountFields 是各 login 端点 WireAccount 的公共字段。
type AccountFields struct {
	UserID   uint64
	T1       *string
	Expiry   *uint64
	Nickname string
	Pic      string
	Secu     string
	Token    string
}

// DecodeAccountFields 对齐 WireAccount：userid/secu_params/token 走 scalar，
// t1/t_expire 走 optional，nickname/pic 走 text（宽容）。
func DecodeAccountFields(obj map[string]any) (*AccountFields, error) {
	out := &AccountFields{}
	if u, ok := jsonutil.Unsigned(obj["userid"]); ok {
		out.UserID = u
	}
	if s, ok := jsonutil.Text(obj["secu_params"]); ok {
		out.Secu = s
	}
	if s, ok := jsonutil.Text(obj["token"]); ok {
		out.Token = s
	}
	out.T1 = jsonutil.OptionalText(obj["t1"])
	out.Expiry = jsonutil.OptionalUint(obj["t_expire_time"])
	if s, ok := jsonutil.Text(obj["nickname"]); ok {
		out.Nickname = s
	}
	if s, ok := jsonutil.Text(obj["pic"]); ok {
		out.Pic = s
	}
	return out, nil
}

// AssembleAuthorization 对齐 module/login.rs / login_cellphone.rs 的 authorization()：
// credentials 字段优先，回退到 account 字段；校验 userid 与 token 非空。
func AssembleAuthorization(account *AccountFields, secret *SecretCandidate) (*domain.LoginAuthorization, error) {
	userID := account.UserID
	if secret.UserID != nil {
		userID = *secret.UserID
	}
	if userID == 0 || userID > 1<<63-1 || secret.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "服务未返回有效登录凭证")
	}
	out := &domain.LoginAuthorization{}
	out.UserID = userID
	out.Token = secret.Token
	refresh := secret.T1
	if refresh == nil || *refresh == "" {
		refresh = account.T1
	}
	if refresh != nil && *refresh != "" {
		out.RefreshCredential = refresh
	}
	expiry := secret.Expiry
	if expiry == nil || *expiry == 0 {
		expiry = account.Expiry
	}
	if expiry != nil && *expiry > 0 {
		out.ExpiresAtSeconds = expiry
	}
	out.Nickname = account.Nickname
	if secret.Nickname != nil {
		out.Nickname = *secret.Nickname
	}
	out.AvatarURL = account.Pic
	if secret.Pic != nil {
		out.AvatarURL = *secret.Pic
	}
	return out, nil
}

// ValidMobile 对齐 module/login_cellphone.rs:19-21：
// 11 位、1 开头、全 ASCII 数字。
func ValidMobile(mobile string) bool {
	if len(mobile) != 11 || mobile[0] != '1' {
		return false
	}
	for i := 0; i < len(mobile); i++ {
		if mobile[i] < '0' || mobile[i] > '9' {
			return false
		}
	}
	return true
}

// MaskMobile 对齐 login_cellphone.rs:170 的脱敏手机号：前 2 位 + "*****" + 末 1 位。
func MaskMobile(mobile string) string {
	if len(mobile) < 11 {
		return mobile
	}
	return mobile[:2] + "*****" + mobile[10:]
}
