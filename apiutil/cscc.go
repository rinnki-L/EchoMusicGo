// CSCC 上报传输，对齐上游 util/request.rs:663-697 的 request_cscc：
// 固定直连 http://d.kugou.com（无网关签名/账号默认参数），仅三条上报路径。
// 错误文本不含 URL/body（body 可能是加密的上报数据）。
package apiutil

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"

	"probe/apierr"
)

// RequestCSCC 对齐 request_cscc：path ∈ {/v3/qrydid,/v2/gen,/v2/post}。
// 非 /v3/qrydid 带 KG-Rec + Cscc UA；POST 带 octet-stream body。
func (c *Client) RequestCSCC(ctx context.Context, path, method string, params map[string]string, body []byte) ([]byte, error) {
	switch path {
	case "/v3/qrydid", "/v2/gen", "/v2/post":
	default:
		return nil, apierr.New(apierr.KindInput, "无效上报路径")
	}
	u := "http://d.kugou.com" + path
	if len(params) > 0 {
		q := url.Values{}
		for k, v := range params {
			q.Set(k, v)
		}
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "无效上报请求")
	}
	if path != "/v3/qrydid" {
		req.Header.Set("KG-Rec", "1")
		ua := "Android9-1070-10597-18-0-CsccGen-wifi"
		if path == "/v2/post" {
			ua = "Android9-1070-10597-18-0-CsccPost-wifi"
		}
		req.Header.Set("User-Agent", ua)
	}
	if strings.EqualFold(method, http.MethodPost) && len(body) > 0 {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	resp, err := c.receive(req, map[string]string{})
	if err != nil {
		return nil, err
	}
	return resp.Bytes, nil
}
