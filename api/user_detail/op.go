package user_detail

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"probe/api"
	"probe/apiutil"
	"probe/apierr"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserDetail,
		SnakeName:  "user_detail",
		Upstream:   "module/user_detail.rs",
		OriginHint: "usercenter.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_detail 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 无字段：user_detail 的账号身份来自 apiutil.Identity。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足，测试注入假实现）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 user_detail.rs:125-151：先校验登录态 → 装配请求 → Convert。
// 上游用 client.request(host=Some("usercenter.kugou.com")) 直连目标 host；
// Go 端以 Origin=Gateway + Host=host 表达（Host 非空覆盖 Origin 的 host 映射）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*domain.Profile, error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	var timestamp uint64
	if len(now) > 0 {
		timestamp = now[0]
	} else {
		timestamp = uint64(time.Now().Unix())
	}
	portraitPlain, err := json.Marshal(portraitBody{Token: id.Token, Clienttime: timestamp})
	if err != nil {
		return nil, apierr.Encoding()
	}
	p, err := apiutil.UserPortrait(portraitPlain)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(requestBody{
		VisitTime: timestamp,
		UserType:  1,
		P:         p,
		UserID:    id.UserID,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v3/get_my_info",
		Router:   "usercenter.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{"plat": "1"},
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw, id.UserID)
}
