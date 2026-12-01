// 固定图片上传 origin，对齐上游 util/request.rs:700-763 的 upload_playlist_png：
// POST http://imgphp.kugou.com/imageupload/stream.php（30s 超时、octet-stream、无签名/账号）。
// 与头像上传同属 imgphp 图片服务；错误文本不含 URL/图片内容。
package apiutil

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"time"

	"probe/apierr"
)

// UploadPlaylistPNG 上传歌单封面 PNG，返回图片服务原始响应字节。
func (c *Client) UploadPlaylistPNG(ctx context.Context, png []byte, params map[string]string) ([]byte, error) {
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	u := "http://imgphp.kugou.com/imageupload/stream.php"
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(tctx, http.MethodPost, u, bytes.NewReader(png))
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "无效图片上传请求")
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, recvErr := c.receive(req, map[string]string{})
	if recvErr != nil {
		return nil, recvErr
	}
	return resp.Bytes, nil
}
