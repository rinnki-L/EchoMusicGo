package user_info

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"probe/api"
	"probe/apiutil"
	"probe/apierr"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserInfo,
		SnakeName:  "user_info",
		Upstream:   "module/user_info.rs",
		OriginHint: "relation.user.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_info 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 无字段：身份来自 apiutil.Identity。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足，测试注入假实现）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 user_info.rs:54-78：登录校验 → portrait/key → body → 请求 → Convert。
// 上游 client.request(host=Some("relation.user.kugou.com")) 直连目标 host；
// Go 端以 Origin=Gateway + Host=host 表达（Host 非空覆盖 Origin 的 host 映射）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, nowMS ...uint64) (*UserIdentity, error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	var timeMS uint64
	if len(nowMS) > 0 {
		timeMS = nowMS[0]
	} else {
		timeMS = uint64(time.Now().UnixMilli())
	}
	portraitPlain, err := json.Marshal(portraitBody{Clienttime: timeMS, Token: id.Token})
	if err != nil {
		return nil, apierr.Encoding()
	}
	p, err := apiutil.UserPortrait(portraitPlain)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(requestBody{
		P:          p,
		AppID:      3116,
		MID:        id.MID,
		ClientVer:  11440,
		Source:     0,
		ClientTime: timeMS,
		UUID:       "-",
		UserID:     id.UserID,
		Key:        apiutil.TimestampKey(timeMS),
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/get_my_userinfo",
		Router:   "relation.user.kugou.com",
		Method: http.MethodPost,
		Body:   body,
	}
	// 用共享 jsonutil 校验 body 是合法 JSON（纯装配，不发网络）。
	if _, err := jsonutil.Parse(body); err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
