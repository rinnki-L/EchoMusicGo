// Package listentogetherkit 对齐上游 crates/echo-api/src/util/listen_together.rs：
// 一起听共享传输底座——信封解码、账号校验、请求装配、房间参数与初始播放
// 载荷构造。三个 operation（room/music/chat）的 Query 与 convert 留在各自
// api/<op>/ 包内（上游模块头注释：Shared room transport/envelope, not a
// generic public routing API）。
package listentogetherkit

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Client 是一次端点请求的最小传输接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Data 对齐 listen_together.rs::data（:46-70）：严格对象信封，status/error_code
// 走 optional 语义（坏值→nil，不失败）；error_code 与 errcode 二选一；status==0
// 或 code!=0 时按 51002→authentication、其余→business 上抛，message 取
// error_msg 否则 error。成功返回 data（可能为 nil）。
func Data(raw []byte) (any, *apierr.ApiError) {
	parsed, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	status := jsonutil.OptionalUint32(obj["status"])
	code := int64(0)
	if v := jsonutil.OptionalInt(obj["error_code"]); v != nil {
		code = *v
	} else if v := jsonutil.OptionalInt(obj["errcode"]); v != nil {
		code = *v
	}
	msg := ""
	if s, ok := jsonutil.Text(obj["error_msg"]); ok && s != "" {
		msg = s
	} else if s, ok := jsonutil.Text(obj["error"]); ok {
		msg = s
	}
	if (status != nil && *status == 0) || code != 0 {
		var e *apierr.ApiError
		if code == 51002 {
			e = apierr.Authentication(code)
		} else {
			e = apierr.Business(code)
		}
		if msg != "" {
			e.Message = msg
		}
		return nil, e
	}
	return obj["data"], nil
}

// Decode 对齐 listen_together.rs::decode：把 IR 值严格解码到 T（字段级宽容
// 由 jsonutil 的 pointer/text 语义提供）。
func Decode[T any](value any) (T, *apierr.ApiError) {
	var out T
	if err := jsonutil.FromValue(value, &out); err != nil {
		var zero T
		return zero, apierr.Decode()
	}
	return out, nil
}

// Auth 对齐 listen_together.rs::auth：缺 userid 或 token 一律 authentication(51002)。
func Auth(id apiutil.Identity) (map[string]any, *apierr.ApiError) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.Authentication(51002)
	}
	return map[string]any{"userid": id.UserID, "token": id.Token}, nil
}

// Audio 对齐 listen_together.rs::audio（fid 固定 0）。
func Audio(ref domain.ListenTogetherAudioRef) map[string]any {
	return map[string]any{"hash": ref.Hash, "mixsongid": ref.SongID, "fid": 0}
}

// Progress 对齐 listen_together.rs::progress：秒级进度、pause 1/2、play_mode 转字符串。
func Progress(p domain.ListenTogetherInitialPlayback) map[string]any {
	pause := 2
	if p.Playing {
		pause = 1
	}
	return map[string]any{
		"hash":           p.Audio.Hash,
		"album_audio_id": p.Audio.SongID,
		"progress":       p.PositionMS / 1000,
		"pause":          pause,
		"play_mode":      itoaUint(uint64(p.PlayMode)),
	}
}

// Params 对齐 listen_together.rs::params。
func Params(roomID string) map[string]string {
	return map[string]string{"roomid": roomID}
}

// Request 对齐 listen_together.rs::request：默认 Gateway origin、android 签名；
// body==nil 发送空体（对齐 Rust `None`），否则 JSON 序列化。
func Request(ctx context.Context, client Client, id apiutil.Identity, path, method string, params map[string]string, body any) ([]byte, *apierr.ApiError) {
	if params == nil {
		params = map[string]string{}
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   path,
		Method: method,
		Params: params,
	}
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, apierr.Encoding()
		}
		ep.Body = encoded
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	return raw, nil
}

// Remaining 返回 obj 去掉 consumed 键后的副本；空结果返回 nil（序列化成 null，
// 与上游「空 BTreeMap 也照常序列化为 {}」在响应语义上等价：两者都表示无扩展）。
func Remaining(obj map[string]any, consumed ...string) map[string]any {
	if len(obj) == 0 {
		return nil
	}
	drop := make(map[string]struct{}, len(consumed))
	for _, k := range consumed {
		drop[k] = struct{}{}
	}
	out := make(map[string]any, len(obj))
	for k, v := range obj {
		if _, skip := drop[k]; skip {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func itoaUint(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

// 便于调用方构造固定方法，避免各自 import net/http。
var (
	MethodGet  = http.MethodGet
	MethodPost = http.MethodPost
)
