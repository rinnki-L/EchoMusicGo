// provider 传输，对齐上游 util/provider.rs：登录用的第三方（QQ/微信）直连请求。
//
// 与普通 API 请求的区别：目标 host 是固定的第三方白名单，不带 Kugou 签名/账号注入，
// 允许 3xx（重定向由调用方显式处理），并把响应头（Set-Cookie / Location）暴露给调用方。
// 错误文本绝不包含 URL（URL 里可能带 secret/code）。
package apiutil

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	"probe/apierr"
)

// providerHosts 对齐 provider.rs:16-31 的 host 白名单。
var providerHosts = map[string]struct{}{
	"openmobile.qq.com":       {},
	"xui.ptlogin2.qq.com":     {},
	"api.weixin.qq.com":       {},
	"open.weixin.qq.com":      {},
	"long.open.weixin.qq.com": {},
	"ssl.ptlogin2.qq.com":     {},
	"ptlogin2.qq.com":         {},
	"ui.ptlogin2.qq.com":      {},
	"graph.qq.com":            {},
	"connect.qq.com":          {},
}

// providerMaxBytes 对齐 provider.rs:58 的 2 MiB 上限。
const providerMaxBytes = 2 * 1024 * 1024

// ProviderResponse 对齐 provider.rs::Response：原始字节 + 状态码 + 响应头。
type ProviderResponse struct {
	Bytes   []byte
	Status  uint16
	Headers http.Header
}

// ProviderRequest 对齐 provider.rs:13-66：第三方登录请求。允许 2xx/3xx，不跟随重定向。
func (c *Client) ProviderRequest(ctx context.Context, method, rawURL string, headers map[string]string) (*ProviderResponse, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "登录服务地址无效")
	}
	if _, ok := providerHosts[strings.ToLower(u.Hostname())]; !ok ||
		u.Scheme != "https" ||
		(u.Port() != "" && u.Port() != "443") ||
		u.User != nil {
		return nil, apierr.New(apierr.KindInput, "登录服务地址无效")
	}

	timeout := c.timeoutDuration()
	reqCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	req, err := http.NewRequestWithContext(reqCtx, method, rawURL, nil)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "登录服务地址无效")
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}

	resp, err := c.client().Do(req)
	if err != nil {
		return nil, classifyTransportError(err, "登录服务网络请求失败", apierr.RequestDiagnostics{Phase: "send"})
	}
	defer resp.Body.Close()

	status := uint16(resp.StatusCode)
	// 2xx 与 3xx 都算有效响应：重定向由调用方读取 Location 处理（provider.rs:38-41）。
	if status < 200 || status >= 400 {
		return nil, apierr.New(apierr.KindHTTP, "登录服务暂时不可用")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, providerMaxBytes+1))
	if err != nil {
		return nil, classifyTransportError(err, "登录响应读取失败", apierr.RequestDiagnostics{Phase: "response_body"})
	}
	if len(body) > providerMaxBytes {
		return nil, apierr.Decode()
	}
	return &ProviderResponse{Bytes: body, Status: status, Headers: resp.Header.Clone()}, nil
}
