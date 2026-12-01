// Package videocollect 对齐上游 mv_collect.rs / mv_collect_del.rs 的共享 cloud 协议：
// PlaylistEnvelope（AES/RSA）加密 body，Origin=VideoCollect（collectservice.kugou.com），
// 响应可能是明文 JSON 或需用 envelope 解密的密文。
package videocollect

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"net/http"
	"strconv"
	"strings"
	"time"

	"probe/apierr"
	"probe/apiutil"
)

// Ack 对齐 mv_collect.rs 的 Ack：只表示已受理。
type Ack struct {
	Accepted bool `json:"accepted"`
}

// Client 需要云传输（*apiutil.Client 天然满足）。
type Client interface {
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 mv_collect.rs / mv_collect_del.rs：remove=false 为收藏，true 为取消收藏。
func Execute(ctx context.Context, client Client, id apiutil.Identity, videoID uint64, remove bool) (*Ack, error) {
	if id.UserID == 0 || videoID == 0 {
		return nil, apierr.New(apierr.KindInput, "请先登录并选择有效视频")
	}
	now := uint64(time.Now().Unix())
	envelope, err := apiutil.NewPlaylistEnvelope(map[string]any{
		"ctype": 2, "data": []map[string]any{{"obj_id": videoID}},
	}, id.UserID, id.Token)
	if err != nil {
		return nil, asApiError(err)
	}
	userAgent := "Android9-1070-${clientver}-18-0-MV/Care-wifi"
	path := "/v1/collect"
	if remove {
		userAgent = "Android9-1070-${clientver}-18-0-MV/UnCare-wifi"
		path = "/v1/cancel_collect"
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginVideoCollect,
		Path:   path,
		Method: http.MethodPost,
		Params: map[string]string{
			"clienttime": strconv.FormatUint(now, 10),
			"mid":        id.MID,
			"key":        apiutil.TimestampKey(now),
			"dfid":       id.DFID,
			"clientver":  "11440",
			"appid":      "3116",
			"p":          strings.ToUpper(envelope.Portrait),
		},
		Body: envelope.Body,
		Headers: map[string]string{
			"User-Agent":   userAgent,
			"KG-THash":     randomTHash(),
			"Content-Type": "application/json",
		},
	}
	raw, reqErr := client.RequestCloud(ctx, id, ep)
	if reqErr != nil {
		return nil, asApiError(reqErr)
	}
	plaintext := raw
	if len(raw) == 0 || raw[0] != '{' {
		plaintext, reqErr = envelope.Decrypt(raw)
		if reqErr != nil || len(plaintext) == 0 {
			return nil, apierr.Decode()
		}
	}
	return Convert(plaintext)
}

// Convert 对齐 mv_collect.rs 的 convert：status==1 且 error_code==0 才受理。
func Convert(raw []byte) (*Ack, error) {
	var env struct {
		Status    uint32 `json:"status"`
		ErrorCode int64  `json:"error_code"`
	}
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	return &Ack{Accepted: true}, nil
}

func randomTHash() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return strconv.FormatUint(uint64(binary.BigEndian.Uint32(b[:])%0x0fff_ffff), 10)
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
