// BSS 上传传输，对齐上游 util/request.rs:469-511 的 request_cloud_upload：
// 固定 UA/KG 头、可选 Authorization、空 POST 显式 Content-Length: 0、
// 二进制体的 Content-Type 由 bucket 决定（cmtimg → image/*，其余
// application/octet-stream）。查询参数由调用方（各上传端点）负责校验与签名。
//
// 纪律：错误只含固定分类，绝不嵌入 URL、签名 query 或 Authorization。
package apiutil

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"probe/apierr"
)

// bssUploadUserAgent 对齐 request.rs:484。
const bssUploadUserAgent = "Android15-1070-11440-201-0-wifi"

// RequestCloudUpload 对齐 request.rs:469-511：向调用方校验过的 BSS/图片上传
// URL 发原始请求并返回响应字节。params 会原样进入 query（调用方已签名）。
func (c *Client) RequestCloudUpload(ctx context.Context, rawURL, method string, params map[string]string, authorization string, body []byte) ([]byte, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, apierr.New(apierr.KindInput, "无效上传请求")
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if method != http.MethodGet && method != http.MethodPost {
		return nil, apierr.New(apierr.KindInput, "无效上传请求")
	}
	u := rawURL
	if len(params) > 0 {
		q := url.Values{}
		for key, value := range params {
			q.Set(key, value)
		}
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "无效上传请求")
	}
	req.Header.Set("User-Agent", bssUploadUserAgent)
	req.Header.Set("KG-RC", "1")
	req.Header.Set("KG-Rec", "1")
	req.Header.Set("KG-THash", bssTraceHash())
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	if method == http.MethodPost && len(body) == 0 {
		// Axios 对 initiate/complete 发 Content-Length: 0；BSS 在 HTTP/2 下
		// 拒绝没有 framing 的空 POST（411）。
		req.Body = http.NoBody
		req.ContentLength = 0
		req.Header.Set("Content-Length", "0")
	} else if len(body) > 0 {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		contentType := "application/octet-stream"
		if params["bucket"] == "cmtimg" {
			contentType = "image/*"
		}
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.receive(req, nil)
	if err != nil {
		return nil, err
	}
	return resp.Bytes, nil
}

// bssTraceHash 对齐 request.rs:477-478：随机 7 位十六进制 trace hash。
// 只用 crypto/rand，不参与签名；失败时给固定占位（不是凭证）。
func bssTraceHash() string {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "0000000"
	}
	n := binary.BigEndian.Uint32(raw[:]) % 0x0fff_ffff
	return fmt.Sprintf("%07x", n)
}
