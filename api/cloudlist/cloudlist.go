// Package cloudlist 对齐上游 crates/echo-api/src/util/cloudlist.rs：
// 云歌单共享传输底座——账号/ID/文本校验、信封解码、keyed_time、写参数与
// AES/RSA 加密请求。端点 DTO 与 convert 留在各自的 api/<op>/ 包内
// （上游模块头注释：Shared transport only）。
package cloudlist

import (
	"context"
	"math"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// codeAuthError 对齐 cloudlist.rs:45-47：云歌单用 20017 表示认证失败。
const codeAuthError int64 = 20017

// cloudListRouter 是云歌单的网关转发目标（cloudlist.rs:80）。
const cloudListRouter = "cloudlist.service.kugou.com"

// Account 对齐 cloudlist.rs:13-19：账号态缺 userid 或 token 一律「请先登录」。
func Account(id apiutil.Identity) *apierr.ApiError {
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return nil
}

// ValidID 对齐 cloudlist.rs:20-26：0 与超过 i64 上限的 ID 都无效。
func ValidID(value uint64) *apierr.ApiError {
	if value == 0 || value > math.MaxInt64 {
		return apierr.New(apierr.KindInput, "云歌单或文件 ID 无效")
	}
	return nil
}

// Text 对齐 cloudlist.rs:27-33：空（allow_empty 时除外）、超字节上限、
// 含 NUL 都是「歌单文本参数无效」。
func Text(value string, limit int, allowEmpty bool) *apierr.ApiError {
	if (!allowEmpty && strings.TrimSpace(value) == "") || len(value) > limit || strings.ContainsRune(value, 0) {
		return apierr.New(apierr.KindInput, "歌单文本参数无效")
	}
	return nil
}

// Decode 对齐 cloudlist.rs:34-50：status/error_code 严格解码 → 20017 →
// 业务失败 → data 解码为 T。调用方按上游 `decode::<Option<Data>>().unwrap_or_default()`
// 使用值类型 T：data 缺失/null 返回零值；根节点形状仍严格（上游 from_value）。
func Decode[T any](raw []byte) (T, *apierr.ApiError) {
	var zero T
	var env jsonutil.Envelope[any]
	if err := apiutil.Decode(raw, &env); err != nil {
		return zero, apierr.Decode()
	}
	if env.Status != 1 && env.ErrorCode == codeAuthError {
		return zero, apierr.Authentication(codeAuthError)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return zero, failure
	}
	if env.Data == nil {
		// 对应上游 Option<Data> 的 None → unwrap_or_default。
		return zero, nil
	}
	if !rootMatches(reflect.TypeOf(zero), env.Data) {
		return zero, apierr.Decode()
	}
	var out T
	if err := jsonutil.FromValue(env.Data, &out); err != nil {
		return zero, apierr.Decode()
	}
	return out, nil
}

// rootMatches 只校验根节点形状：jsonutil.FromValue 的根节点按设计是宽容的
// （为结构体字段服务），而上游 from_value 对根类型严格。
func rootMatches(t reflect.Type, src any) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		_, ok := src.(map[string]any)
		return ok
	case reflect.Slice:
		_, ok := src.([]any)
		return ok
	default:
		return true
	}
}

// KeyedTime 对齐 cloudlist.rs:51-56：md5(secret + seconds) 小写 hex。
// 复用 apiutil.TimestampKey（同一占位符常量，见 apiutil/timestamp.go:9-19）。
func KeyedTime(seconds uint64) string {
	return apiutil.TimestampKey(seconds)
}

// WriteParams 对齐 cloudlist.rs:57-64：明文写请求的 query 参数。
// 上游返回 Result 只因时钟可能失败；Go 的 time.Now 不会失败，故直接返回 map。
func WriteParams(id apiutil.Identity) map[string]string {
	return map[string]string{
		"last_time": strconv.FormatUint(NowSeconds(), 10),
		"last_area": "gztx",
		"userid":    strconv.FormatUint(id.UserID, 10),
		"token":     id.Token,
	}
}

// Client 是 RequestCloud 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// NowSeconds 对齐 request::unix_seconds() 的秒级时钟。
func NowSeconds() uint64 { return uint64(time.Now().Unix()) }

// Encrypted 对齐 cloudlist.rs:65-100 的生产路径：真随机 seed + 系统时间。
// 云传输不签名、query 不带 token/userid，身份在 RSA portrait 里。
func Encrypted(ctx context.Context, client Client, id apiutil.Identity, path string, body any) ([]byte, *apierr.ApiError) {
	return EncryptedAt(ctx, client, id, path, body, NowSeconds(), "")
}

// EncryptedAt 是测试缝：seed 为空走 apiutil.NewPlaylistEnvelope（真随机）；
// 否则用固定 seed 构造信封，便于断言请求 body 可解密回原 JSON。
// 生产代码只应调用 Encrypted。
func EncryptedAt(ctx context.Context, client Client, id apiutil.Identity, path string, body any, now uint64, seed string) ([]byte, *apierr.ApiError) {
	if apiErr := Account(id); apiErr != nil {
		return nil, apiErr
	}
	var envelope *apiutil.PlaylistEnvelope
	var err error
	if seed == "" {
		envelope, err = apiutil.NewPlaylistEnvelope(body, id.UserID, id.Token)
	} else {
		envelope, err = apiutil.PlaylistEnvelopeWithSeed(body, id.UserID, id.Token, seed)
	}
	if err != nil {
		return nil, asApiError(err)
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   path,
		Router: cloudListRouter,
		Method: http.MethodPost,
		Params: map[string]string{
			"clienttime": strconv.FormatUint(now, 10),
			"key":        KeyedTime(now),
			// 上游 portrait.to_uppercase()（cloudlist.rs:85）。
			"p": strings.ToUpper(envelope.Portrait),
		},
		// 云传输发送原始密文字节，不是 base64（cloudlist.rs:87）。
		Body: envelope.Body,
		Headers: map[string]string{
			"Content-Type": "application/json;charset=utf-8",
			"kg-rc":        "1",
			"kg-thash":     "5d816a0",
			"kg-rec":       "1",
			"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
		},
	}
	raw, err := client.RequestCloud(ctx, id, ep)
	if err != nil {
		return nil, asApiError(err)
	}
	// 成功与 token 失效的响应都是加密体（cloudlist.rs:98）。
	plain, err := envelope.Decrypt(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	return plain, nil
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
