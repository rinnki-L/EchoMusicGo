package login_cellphone

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"probe/api"
	"probe/api/loginkit"
	"probe/apiutil"
	"probe/apierr"
)

const opLoginCellphone = api.OpLoginCellphone

func init() {
	api.Register(api.Entry{
		Op:         opLoginCellphone,
		SnakeName:  "login_cellphone",
		Upstream:   "module/login_cellphone.rs",
		OriginHint: "login_retry",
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

// Query 对齐 module/login_cellphone.rs:12-17（deny_unknown_fields）。
type Query struct {
	Mobile  string
	Code    string
	UserID  *uint64
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// ValidMobile 是 loginkit.ValidMobile 的转出（对齐 module/login_cellphone.rs:19-21）。
func ValidMobile(mobile string) bool { return loginkit.ValidMobile(mobile) }

// Execute 对齐 module/login_cellphone.rs:148-194：
// 校验 → 匿名快照 → 信封/proofs/keyed_time/脱敏手机号 → POST /v7/login_by_verifycode。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Result, error) {
	if !ValidMobile(q.Mobile) || strings.TrimSpace(q.Code) == "" || len(q.Code) > 32 ||
		(q.UserID != nil && *q.UserID == 0) {
		return nil, apierr.New(apierr.KindInput, "请输入手机号码和验证码")
	}
	anonymous := id.Apply(apiutil.DeviceOnly)
	timeMS := nowMilliseconds()
	envelope, err := apiutil.LoginParameterEnvelope(map[string]any{
		"mobile": q.Mobile,
		"code":   q.Code,
	}, timeMS)
	if err != nil {
		return nil, err
	}
	t1, t2, err := loginkit.Proofs(anonymous, timeMS)
	if err != nil {
		return nil, err
	}
	body, err := buildBody(anonymous, q, timeMS, envelope, t1, t2)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginLoginRetry,
		Path:   "/v7/login_by_verifycode",
		Method: http.MethodPost,
		Body:   body,
		Headers: map[string]string{
			"support-calm": "1",
			"User-Agent":   "Android16-1070-11440-130-0-LOGIN-wifi",
		},
	}
	raw, err := client.RequestEndpoint(ctx, anonymous, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw, envelope.Seed)
}

func nowMilliseconds() uint64 { return uint64(time.Now().UnixMilli()) }

// buildBody 是纯函数（时间由参数注入），对齐 module/login_cellphone.rs:170-173。
func buildBody(id apiutil.Identity, q Query, timeMS uint64, envelope *apiutil.ParameterEnvelope, t1, t2 string) ([]byte, error) {
	body := map[string]any{
		"plat":          1,
		"support_multi": 1,
		"t1":            t1,
		"t2":            t2,
		"clienttime_ms": timeMS,
		"mobile":        loginkit.MaskMobile(q.Mobile),
		"key":           loginkit.KeyedTime(timeMS),
		"pk":            envelope.PK,
		"params":        envelope.Params,
		"dfid":          id.DFID,
		"dev":           id.DeviceName,
		"gitversion":    "5f0b7c4",
	}
	if q.UserID != nil {
		body["userid"] = *q.UserID
	}
	out, err := json.Marshal(body)
	if err != nil {
		return nil, apierr.Encoding()
	}
	return out, nil
}
