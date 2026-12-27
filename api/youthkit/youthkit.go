// Package youthkit 复刻上游 util/youth_history.rs：PR300 概念听歌历史/排行的
// 共享协议（签名、公共参数、Concepts 端点）。各端点包只负责自己的 query/convert。
//
// 纪律：签名盐与签名串随源码走；token 只进请求 query/body，绝不进 ApiError。
package youthkit

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Client 是 RequestDiscovery 传输的最小接口（apiutil.Client 天然满足）。
// PR300 概念端点走 request_discovery（cloud+clear_defaults，签名与参数全由
// 端点自带，传输不注入 main-site 身份默认值，youth_history.rs:15-16）。
type Client interface {
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Common 对齐 youth_history.rs:12-21 的公共参数。
func Common(id apiutil.Identity, time uint64) map[string]string {
	return map[string]string{
		"appid":      "3116",
		"clientver":  "11621",
		"clienttime": strconv.FormatUint(time, 10),
		"uuid":       "-",
		"dfid":       id.DFID,
		"mid":        id.MID,
	}
}

// Send 对齐 youth_history.rs:22-57：Android 签名（含空 body）→ request_discovery。
// rank=true 时走 listenservice host 并带 KG-RC/KG-Rec/KG-FAKE 头。
func Send(ctx context.Context, client Client, id apiutil.Identity, rank bool, path, method string, params map[string]string, body []byte, protocol string) ([]byte, *apierr.ApiError) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if params == nil {
		params = map[string]string{}
	}
	params["signature"] = apiutil.SignatureAndroid(params, body)
	origin := apiutil.OriginGateway
	headers := map[string]string{
		"User-Agent":   "Android16-1070-11621-130-0-" + protocol,
		"Content-Type": "application/json; charset=utf-8",
	}
	if rank {
		origin = apiutil.OriginListenService
		headers["KG-RC"] = "1"
		headers["KG-Rec"] = "1"
		headers["KG-FAKE"] = strconv.FormatUint(id.UserID, 10)
	}
	raw, err := client.RequestDiscovery(ctx, id, apiutil.Endpoint{
		Origin:  origin,
		Path:    path,
		Method:  method,
		Params:  params,
		Body:    body,
		Headers: headers,
	})
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	return raw, nil
}

// Rank 对齐 youth_history.rs:59-99：听歌排行请求（kind∈{0,1}）。
func Rank(ctx context.Context, client Client, id apiutil.Identity, kind uint32, path string) ([]byte, *apierr.ApiError) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if kind > 1 {
		return nil, apierr.New(apierr.KindInput, "听歌排行类型无效")
	}
	now := uint64(time.Now().Unix())
	params := Common(id, now)
	params["plat"] = "1070"
	proof, perr := userPortrait(id.Token, now)
	if perr != nil {
		return nil, perr
	}
	body, merr := json.Marshal(map[string]any{
		"userid":    id.UserID,
		"t_userid":  id.UserID,
		"p":         proof,
		"area_code": "1",
		"list_type": kind,
		"cover":     2,
		"concept":   "1",
	})
	if merr != nil {
		return nil, apierr.Encoding()
	}
	return Send(ctx, client, id, true, path, "POST", params, body, "RecentPlayRankProtocol")
}

// userPortrait 对齐 crypto::user_portrait(encode({clienttime,token})) 再大写。
func userPortrait(token string, time uint64) (string, *apierr.ApiError) {
	plain, err := json.Marshal(struct {
		Clienttime uint64 `json:"clienttime"`
		Token      string `json:"token"`
	}{Clienttime: time, Token: token})
	if err != nil {
		return "", apierr.Encoding()
	}
	portrait, perr := apiutil.UserPortrait(plain)
	if perr != nil {
		return "", apierr.Coerce(perr)
	}
	return upperASCII(portrait), nil
}

// Data 对齐 youth_history.rs:101-106：解码信封、判业务失败、返回 data IR。
func Data(raw []byte) (any, *apierr.ApiError) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return nil, nil
	}
	parsed, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	return parsed, nil
}

// Number 对齐 youth_listen_rank.rs:111-114 的 number()：数字或数字字符串 → u64。
func Number(v any) *uint64 {
	if u, ok := jsonutil.Unsigned(v); ok {
		return &u
	}
	return nil
}

// Text 对齐 response::text：display-only 文本，数字按精确无符号渲染，
// null/对象/数组/布尔等一律回落空串，不连坐整行。
func Text(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		if u, ok := jsonutil.Unsigned(t); ok {
			return strconv.FormatUint(u, 10)
		}
		return t.String()
	default:
		if u, ok := jsonutil.Unsigned(v); ok {
			return strconv.FormatUint(u, 10)
		}
		return ""
	}
}

// OptionalString 对齐 youth_listen_rank.rs:116-118：非空字符串才保留。
func OptionalString(v any) *string {
	s, ok := v.(string)
	if !ok || s == "" {
		return nil
	}
	return &s
}

// Rows 对齐 response::list<Row>：null/{} → 空；数组元素必须是对象，否则报错。
func Rows(v any) ([]map[string]any, error) {
	if v == nil {
		return nil, nil
	}
	if obj, ok := v.(map[string]any); ok && len(obj) == 0 {
		return nil, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, errNotList
	}
	out := make([]map[string]any, len(arr))
	for i, e := range arr {
		obj, ok := e.(map[string]any)
		if !ok {
			return nil, errNotList
		}
		out[i] = obj
	}
	return out, nil
}

var errNotList = errors.New("youthkit: 无法解码接口响应字段（应为列表）")

func upperASCII(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}
