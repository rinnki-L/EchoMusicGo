// 头像图片上传，对齐上游 util/request.rs:727-739 的 upload_avatar：
// 固定 imgphp 图片服务、HTTP、无用户/设备身份、无签名、无 cookie；
// Content-Type 由调用方装配成 multipart。错误不写 URL/文件内容。
package apiutil

import (
	"bytes"
	"context"
	"net/http"

	"probe/apierr"
)

// bssAvatarUploadURL 对齐 request.rs:734：固定头像图片服务地址。
const bssAvatarUploadURL = "http://imgphp.kugou.com/imageupload/post.php"

// UploadAvatar 上传头像 multipart 体，返回图片服务原始响应字节。
func (c *Client) UploadAvatar(ctx context.Context, body []byte, contentType string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bssAvatarUploadURL, bytes.NewReader(body))
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "无效头像上传请求")
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.receive(req, nil)
	if err != nil {
		return nil, err
	}
	return resp.Bytes, nil
}
