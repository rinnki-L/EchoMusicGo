// Package login_cellphone 对应上游 crates/echo-api/src/module/login_cellphone.rs：
// 手机验证码登录（POST /v7/login_by_verifycode，Origin=LoginRetry）。
// 上游在 error_code==34175 时返回「选择账号」候选列表，其余成功回包解密为
// LoginAuthorization；两种结果由 Execute 的 any 返回，调用方按类型分支。
package login_cellphone

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"probe/api"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
)

const opLoginCellphone = api.OpLoginCellphone

func init() {
	api.Register(api.Entry{
		Op:         opLoginCellphone,
		SnakeName:  "login_cellphone",
		Upstream:   "module/login_cellphone.rs",
		OriginHint: "loginserviceretry.kugou.com /v7/login_by_verifycode",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login_cellphone 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 module/login_cellphone.rs:9-14（deny_unknown_fields）。
// Code 是短信验证码：一次性凭证，不写入日志或错误文本。
type Query struct {
	Mobile string  `json:"mobile"`
	Code   string  `json:"code"`
	UserID *uint64 `json:"user_id"`
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// nowMilliseconds 对齐 request::unix_milliseconds；测试可替换成固定时钟。
var nowMilliseconds = func() uint64 { return uint64(time.Now().UnixMilli()) }

// Execute 对齐 module/login_cellphone.rs:137-193：
// 校验手机号/验证码 → 匿名设备身份 → 参数信封 + t1/t2 → POST 验证码登录。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (any, error) {
	if !loginkit.ValidMobile(q.Mobile) ||
		strings.TrimSpace(q.Code) == "" || len(q.Code) > 32 ||
		(q.UserID != nil && *q.UserID == 0) {
		return nil, apierr.New(apierr.KindInput, "请输入手机号码和验证码")
	}
	anonymous := id.Apply(apiutil.DeviceOnly)
	timestamp := nowMilliseconds()
	envelope, err := apiutil.LoginParameterEnvelope(map[string]any{
		"mobile": q.Mobile,
		"code":   q.Code,
	}, timestamp)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	t1, t2, err := loginkit.Proofs(anonymous, timestamp)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	body := map[string]any{
		"plat":          1,
		"support_multi": 1,
		"t1":            t1,
		"t2":            t2,
		"clienttime_ms": timestamp,
		"mobile":        loginkit.MaskMobile(q.Mobile),
		"key":           loginkit.KeyedTime(timestamp),
		"pk":            envelope.PK,
		"params":        envelope.Params,
		"dfid":          anonymous.DFID,
		"dev":           anonymous.DeviceName,
		"gitversion":    "5f0b7c4",
	}
	if q.UserID != nil {
		body["userid"] = *q.UserID
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, reqErr := client.RequestEndpoint(ctx, anonymous, apiutil.Endpoint{
		Origin: apiutil.OriginLoginRetry,
		Path:   "/v7/login_by_verifycode",
		Method: http.MethodPost,
		Body:   payload,
		Headers: map[string]string{
			"support-calm": "1",
			"User-Agent":   "Android16-1070-11440-130-0-LOGIN-wifi",
		},
	})
	if reqErr != nil {
		return nil, apierr.Coerce(reqErr)
	}
	return Convert(raw, envelope.Seed)
}
