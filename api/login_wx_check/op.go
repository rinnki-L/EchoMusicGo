// Package login_wx_check 对应上游 module/login_wx_check.rs：微信二维码状态长轮询。
// 响应可能挂起 ~45s；真实登录需微信 App 扫码确认，本机无法端到端验证。
package login_wx_check

import (
	"context"
	"net/http"
	"net/url"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpLoginWxCheck,
		SnakeName:  "login_wx_check",
		Upstream:   "module/login_wx_check.rs",
		OriginHint: "long.open.weixin.qq.com /connect/l/qrconnect",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "login_wx_check 查询类型不匹配")
			}
			client, ok2 := c.(Client)
			if !ok2 {
				return nil, apierr.New(apierr.KindInternal, "login_wx_check 传输客户端不支持 provider 请求")
			}
			return Execute(ctx, client, *query)
		},
	})
}

// Query 对齐 login_wx_check.rs:9-12（deny_unknown_fields）。
type Query struct {
	Key string
}

// Status 对齐 login_wx_check.rs:21-25。
type Status struct {
	State string  `json:"state"`
	Code  *string `json:"code"`
}

// Client 需要 provider 直连。
type Client interface {
	ProviderRequest(ctx context.Context, method, rawURL string, headers map[string]string) (*apiutil.ProviderResponse, error)
}

var _ Client = (*apiutil.Client)(nil)

type wireStatus struct {
	WxErrcode int64  `json:"wx_errcode"`
	WxCode    string `json:"wx_code"`
}

// Execute 对齐 login_wx_check.rs:44-66。
func Execute(ctx context.Context, client Client, q Query) (*Status, error) {
	if q.Key == "" || len(q.Key) > 256 {
		return nil, apierr.New(apierr.KindInput, "微信二维码会话无效")
	}
	q2 := url.Values{}
	q2.Set("f", "json")
	q2.Set("uuid", q.Key)
	rawURL := "https://long.open.weixin.qq.com/connect/l/qrconnect?" + q2.Encode()
	resp, reqErr := client.ProviderRequest(ctx, http.MethodGet, rawURL, nil)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(resp.Bytes)
}

// Convert 对齐 login_wx_check.rs:26-43。
func Convert(raw []byte) (*Status, error) {
	var wire wireStatus
	if err := jsonutil.Decode(raw, &wire); err != nil {
		return nil, apierr.Decode()
	}
	var state string
	switch wire.WxErrcode {
	case 408:
		state = "waiting"
	case 404:
		state = "scanned"
	case 402, 403:
		state = "expired"
	case 405:
		if wire.WxCode == "" || len(wire.WxCode) > 4096 {
			return nil, apierr.New(apierr.KindProvider, "微信扫码状态异常，请重新获取二维码")
		}
		state = "provider_code"
	default:
		return nil, apierr.New(apierr.KindProvider, "微信扫码状态异常，请重新获取二维码")
	}
	var code *string
	if state == "provider_code" && wire.WxCode != "" {
		c := wire.WxCode
		code = &c
	}
	return &Status{State: state, Code: code}, nil
}
