package captcha_sent

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/api/loginkit"
	"probe/apiutil"
	"probe/apierr"
)

const opCaptchaSent = api.OpCaptchaSent

const loginHost = "login.user.kugou.com"

func init() {
	api.Register(api.Entry{
		Op:         opCaptchaSent,
		SnakeName:  "captcha_sent",
		Upstream:   "module/captcha_sent.rs",
		OriginHint: "gateway",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "captcha_sent 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 module/captcha_sent.rs:8-11。
type Query struct {
	Mobile string
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 module/captcha_sent.rs:18-46：校验手机号 → 匿名快照且 dfid="-"
// → POST /v7/send_mobile_code（host=login.user.kugou.com）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Result, error) {
	if !loginkit.ValidMobile(q.Mobile) {
		return nil, apierr.New(apierr.KindInput, "请输入正确的手机号码")
	}
	anonymous := id.Apply(apiutil.DeviceOnly)
	anonymous.DFID = "-"
	body, err := json.Marshal(map[string]any{"businessid": 5, "mobile": q.Mobile, "plat": 3})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Router:   loginHost,
		Path:   "/v7/send_mobile_code",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, anonymous, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
