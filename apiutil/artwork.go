// 动态专辑封面：固定公开 artwork origin 的 GET 请求，逐行对齐
// EchoMusicNext crates/echo-api/src/util/request.rs:740-762 的
// album_dynamic_cover。
//
// 与网关端点不同：此请求没有账号/设备身份，不注入 appid=3116 等默认参数，
// 也不用 Android 签名——用 AlbumCoverSignature（saltAlbum，不含 body）。
// 因此它单独成方法，不走 assembleEndpoint。错误与日志绝不嵌入签名 query。
package apiutil

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"probe/apierr"
)

// albumArtworkHost 是动态封面的固定公开 CDN（request.rs:755）。
const albumArtworkHost = "https://kmrcdn.service.kugou.com"

// AlbumArtwork 发起动态专辑封面请求，返回响应体字节。params 由调用方给出
// （appid/clientver/data/isCdn/query），本方法补 signature 并加固定头。
func (c *Client) AlbumArtwork(ctx context.Context, params map[string]string) ([]byte, error) {
	req, signed, err := albumArtworkRequest(ctx, params)
	if err != nil {
		return nil, err
	}
	resp, err := c.receive(req, signed)
	if err != nil {
		return nil, err
	}
	return resp.Bytes, nil
}

// albumArtworkRequest 装配请求并返回签名后的参数快照（供测试逐字段断言）。
func albumArtworkRequest(ctx context.Context, params map[string]string) (*http.Request, map[string]string, error) {
	signed := make(map[string]string, len(params)+1)
	for k, v := range params {
		if k == "signature" {
			continue
		}
		signed[k] = v
	}
	signed["signature"] = AlbumCoverSignature(signed)

	query := url.Values{}
	for k, v := range signed {
		query.Set(k, v)
	}
	fullURL := albumArtworkHost + "/v2/album/audio?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		// 错误文案固定，不带 URL/签名 query。
		return nil, nil, apierr.New(apierr.KindInput, "无效接口请求")
	}
	req.Header.Set("dfid", "-")
	req.Header.Set("mid", "undefined")
	req.Header.Set("clienttime", strconv.FormatInt(time.Now().Unix(), 10))
	return req, signed, nil
}
