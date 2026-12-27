// Package captcha_sent 对应上游 crates/echo-api/src/module/captcha_sent.rs：
// 发送手机验证码（POST /v7/send_mobile_code，网关 x-router login.user.kugou.com）。
// 只带设备 MID，不发当前账号凭证与设备 DFID。
package captcha_sent

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
)

const opCaptchaSent = api.OpCaptchaSent

func init() {
	api.Register(api.Entry{
		Op:         opCaptchaSent,
		SnakeName:  "captcha_sent",
		Upstream:   "module/captcha_sent.rs",
		OriginHint: "gateway /v7/send_mobile_code（x-router: login.user.kugou.com）",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "captcha_sent 查询类型不匹配")
			}
			dto, err := Execute(ctx, c, id, *query)
			if err != nil {
				return nil, err
			}
			return dto, nil
		},
	})
}

// Query 对齐 module/captcha_sent.rs:9-12。
type Query struct {
	Mobile string `json:"mobile"`
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Acknowledgement 对齐 captcha_sent.rs:21：AckEnvelope 成功即 sent=true。
type Acknowledgement struct {
	Sent bool `json:"sent"`
}

// Execute 对齐 module/captcha_sent.rs:23-43。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Acknowledgement, error) {
	if !loginkit.ValidMobile(q.Mobile) {
		return nil, apierr.New(apierr.KindInput, "请输入正确的手机号码")
	}
	anonymous := id.Apply(apiutil.DeviceOnly)
	anonymous.DFID = "-"
	body, err := json.Marshal(map[string]any{
		"businessid": 5,
		"mobile":     q.Mobile,
		"plat":       3,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, reqErr := client.RequestEndpoint(ctx, anonymous, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Router: "login.user.kugou.com",
		Path:   "/v7/send_mobile_code",
		Method: http.MethodPost,
		Body:   body,
	})
	if reqErr != nil {
		return nil, apierr.Coerce(reqErr)
	}
	return Convert(raw)
}
