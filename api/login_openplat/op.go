// Package login_openplat 对应上游 module/login_openplat.rs：平台（微信）登录。
// 两阶段：Authorize{code} 用微信 OAuth 换 openid/access_token（provider 直连）；
// Finish{authorization} 走 openplat(partner=36) 换 Kugou 登录态。真实登录需微信 App 扫码。
package login_openplat

import (
	"context"
	"net/http"
	"net/url"

	"probe/api"
	"probe/api/loginkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLoginOpenplat,
		SnakeName:  "login_openplat",
		Upstream:   "module/login_openplat.rs",
		OriginHint: "api.weixin.qq.com OAuth + gateway /v6/login_by_openplat (partner=36)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login_openplat 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "login_openplat 传输客户端不支持 provider 请求")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Stage 对齐 login_openplat.rs:68-75 的 tagged enum（tag = "stage"）。
type Stage string

const (
	StageAuthorize Stage = "authorize"
	StageFinish    Stage = "finish"
)

// Query 对齐 login_openplat.rs:68-75：一个 stage 一套字段。
type Query struct {
	Stage         Stage
	Code          string
	Authorization loginkit.Authorization
}

// Client 需要网关请求 + provider 直连（*apiutil.Client 天然满足两者）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	ProviderRequest(ctx context.Context, method, rawURL string, headers map[string]string) (*apiutil.ProviderResponse, error)
}

var _ Client = (*apiutil.Client)(nil)

const maxCodeBytes = 4096

// Execute 对齐 login_openplat.rs:101-155。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (any, error) {
	switch q.Stage {
	case StageAuthorize:
		return authorize(ctx, client, q.Code)
	case StageFinish:
		raw, seed, apiErr := loginkit.Openplat(ctx, client, id, 36, q.Authorization)
		if apiErr != nil {
			return nil, apiErr
		}
		auth, err := ConvertFinish(raw, seed)
		if err != nil {
			return nil, err
		}
		return auth, nil
	default:
		return nil, apierr.New(apierr.KindInput, "未知登录阶段")
	}
}

// authorize 对齐 login_openplat.rs:105-128：微信 OAuth access_token 交换。
func authorize(ctx context.Context, client Client, code string) (*loginkit.Authorization, error) {
	if code == "" || len(code) > maxCodeBytes {
		return nil, apierr.New(apierr.KindInput, "微信授权码无效")
	}
	q := url.Values{}
	q.Set("secret", loginkit.WXLiteSecret)
	q.Set("appid", loginkit.WXLiteAppID)
	q.Set("code", code)
	q.Set("grant_type", "authorization_code")
	rawURL := "https://api.weixin.qq.com/sns/oauth2/access_token?" + q.Encode()
	resp, reqErr := client.ProviderRequest(ctx, http.MethodPost, rawURL, nil)
	if reqErr != nil {
		return nil, reqErr
	}
	return ConvertOAuth(resp.Bytes)
}
