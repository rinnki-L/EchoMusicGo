// Package login_qq 对应上游 module/login_qq.rs：QQ 授权凭证换取 Kugou 登录态。
// 需外部已获得 QQ OAuth Authorization(openid/access_token)；真实登录需 QQ App 扫码，
// 本机仅能单测协议装配与转换。
package login_qq

import (
	"context"

	"probe/api"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLoginQq,
		SnakeName:  "login_qq",
		Upstream:   "module/login_qq.rs",
		OriginHint: "gateway.kugou.com /v6/login_by_openplat (partner=1)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login_qq 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 login_qq.rs:70-73（deny_unknown_fields）。
type Query struct {
	Authorization loginkit.Authorization
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 login_qq.rs:74-82：openplat(partner=1) → 解密凭证。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.LoginAuthorization, error) {
	raw, seed, apiErr := loginkit.Openplat(ctx, client, id, 1, q.Authorization)
	if apiErr != nil {
		return nil, apiErr
	}
	return Convert(raw, seed)
}
