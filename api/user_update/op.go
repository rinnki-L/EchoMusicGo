// Package user_update 对应上游 crates/echo-api/src/module/user_update.rs：
// 当前账号的资料差分补丁（POST /v1/update_userinfo，网关 + x-router，
// request_grade 传输：身份在加密体里，query 无 token/userid、无 Android 签名）。
//
// 语义对齐上游：性别 >2 无效；昵称/省份/城市空串无效；生日与个性签名允许空串
// （表示清空）；个性签名按 UTF-16 码元计数，最多 120；补丁为空直接报错。
package user_update

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
	"unicode/utf16"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserUpdate,
		SnakeName:  "user_update",
		Upstream:   "module/user_update.rs",
		OriginHint: "gateway.kugou.com /v1/update_userinfo（x-router: update.user.kugou.com）",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_update 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_update 缺少模式化传输能力")
			}
			dto, apiErr := Execute(ctx, client, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 user_update.rs:12-21（上游 deny_unknown_fields）：
// 每个字段 nil 表示不变；生日/个性签名的空串表示清空。
type Query struct {
	Nickname  *string
	Gender    *uint32
	Birthday  *string
	Signature *string
	Province  *string
	City      *string
}

// Client 需要 request_grade 式模式化传输（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// requestGrade 对齐 request_grade = send_endpoint(cloud=true, clear_defaults=true)
// （request.rs:439-448）：query 清空全部默认参数，身份与签名都在请求体里。
var requestGrade = apiutil.RequestMode{Cloud: true, ClearDefaults: true}

// nowSeconds 对齐 request::unix_seconds；测试可替换成固定时钟。
var nowSeconds = func() uint64 { return uint64(time.Now().Unix()) }

// fields 对齐 user_update.rs:32-60：校验并映射成上游 wire 键名（sex 而非 gender）。
func fields(q Query) (map[string]string, *apierr.ApiError) {
	out := map[string]string{}
	if q.Gender != nil {
		if *q.Gender > 2 {
			return nil, apierr.New(apierr.KindInput, "性别无效")
		}
		out["sex"] = strconv.FormatUint(uint64(*q.Gender), 10)
	}
	for _, field := range []struct {
		key   string
		value *string
	}{
		{"nickname", q.Nickname},
		{"birthday", q.Birthday},
		{"signature", q.Signature},
		{"province", q.Province},
		{"city", q.City},
	} {
		if field.value == nil {
			continue
		}
		value := *field.value
		if value == "" && field.key != "signature" && field.key != "birthday" {
			return nil, apierr.New(apierr.KindInput, "资料字段不能为空")
		}
		if field.key == "signature" && len(utf16.Encode([]rune(value))) > 120 {
			return nil, apierr.New(apierr.KindInput, "个性签名最多120个字符")
		}
		out[field.key] = value
	}
	if len(out) == 0 {
		return nil, apierr.New(apierr.KindInput, "资料没有变化")
	}
	return out, nil
}

// Execute 对齐 user_update.rs:61-68：校验补丁 → 共享提交 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Acknowledgement, *apierr.ApiError) {
	data, apiErr := fields(q)
	if apiErr != nil {
		return nil, apiErr
	}
	raw, apiErr := SubmitFields(ctx, client, id, data)
	if apiErr != nil {
		return nil, apiErr
	}
	return Convert(raw)
}

// SubmitFields 对齐 user_update.rs:70-97（上游 pub(crate) submit_fields）：
// 账号写协议，与 user_update_avatar 共用；调用方各自负责响应转换。
func SubmitFields(ctx context.Context, client Client, id apiutil.Identity, data map[string]string) ([]byte, *apierr.ApiError) {
	if apiErr := requireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	time := nowSeconds()
	plain, err := json.Marshal(map[string]any{"clienttime": time, "token": id.Token})
	if err != nil {
		return nil, apierr.Encoding()
	}
	p, err := apiutil.UserPortrait(plain)
	if err != nil {
		return nil, asTransportError(err)
	}
	body, err := json.Marshal(map[string]any{
		"clienttime": time,
		"appid":      3116,
		"clientver":  11440,
		"mid":        id.MID,
		"uuid":       "-",
		"userid":     id.UserID,
		"key":        apiutil.TimestampKey(time),
		"p":          p,
		"data":       data,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpointMode(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/update_userinfo",
		Router: "update.user.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{},
		Body:   body,
	}, requestGrade)
	if err != nil {
		return nil, asTransportError(err)
	}
	return raw, nil
}

// requireAccount 对齐 util/user_protocol.rs:10-15：固定文案「请先登录」。
func requireAccount(id apiutil.Identity) *apierr.ApiError {
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return nil
}

// asTransportError 保留 ApiError（含 20018 登录过期），其余按传输失败处理。
func asTransportError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
