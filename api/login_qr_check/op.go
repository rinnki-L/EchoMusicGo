package login_qr_check

import (
	"context"
	"net/http"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

const opLoginQrCheck = api.OpLoginQrCheck

func init() {
	api.Register(api.Entry{
		Op:         opLoginQrCheck,
		SnakeName:  "login_qr_check",
		Upstream:   "module/login_qr_check.rs",
		OriginHint: "qr_login",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login_qr_check 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 module/login_qr_check.rs:9-12（deny_unknown_fields）。
type Query struct {
	Key string
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 module/login_qr_check.rs:67-101：校验 key + 匿名快照 + GET 轮询。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.QrLoginStatus, error) {
	if strings.TrimSpace(q.Key) == "" || len(q.Key) > 4096 {
		return nil, apierr.New(apierr.KindInput, "二维码会话无效")
	}
	anonymous := id.Apply(apiutil.DeviceOnly)
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginQrLogin,
		Path:   "/v2/get_userinfo_qrcode",
		Method: http.MethodGet,
		Params: map[string]string{
			"appid":    "3116",
			"srcappid": "2919",
			"plat":     "4",
			"qrcode":   q.Key,
			"dev":      anonymous.DeviceName,
		},
	}
	raw, err := client.RequestEndpoint(ctx, anonymous, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
