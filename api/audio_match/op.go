// Package audio_match 实现听歌识曲端点（上游 module/audio_match.rs）。
//
// 上游把原始 PCM（不套 JSON）作为请求体直传，Origin=Gateway，走普通 Android
// 签名（send_endpoint(false,false)）：签名覆盖 query 参数与原始 PCM body，
// 端点额外带 kg-rc/kg-thash/kg-rec/kg-rf 头与 octet-stream content-type。
package audio_match

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

// maxPCMBytes 对齐上游 audio_match.rs:279：十秒以内的单声道 PCM，16 位样本
// （len%2==0），上限 160000 字节（80000 样本 @8kHz）。
const maxPCMBytes = 160000

func init() {
	api.Register(api.Entry{
		Op: api.OpAudioMatch, SnakeName: "audio_match",
		Upstream: "module/audio_match.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "audio_match 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐上游 audio_match.rs:18-22：唯一入参是 base64 编码的原始 PCM。
type Query struct {
	PCMBase64 string
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐上游 audio_match.rs:271-315：
//
//	base64 解码 → 长度/形状校验 → 组 query(fpid/area_code/include_unpublish/
//	useid/multi_result)+原始 body+固定头 → RequestEndpoint → Convert。
//
// fpid 是毫秒时间戳（上游 SystemTime::now().as_millis）；这里用 time.Now，符合
// 上游语义。错误只来自 apierr 工厂，绝不包含 PCM/URL/签名。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]RecognitionMatch, error) {
	pcm, err := base64.StdEncoding.DecodeString(q.PCMBase64)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "识曲音频编码无效")
	}
	if len(pcm) == 0 || len(pcm) > maxPCMBytes || len(pcm)%2 != 0 {
		return nil, apierr.New(apierr.KindInput, "识曲音频须为十秒以内的单声道 PCM")
	}
	fpid := strconv.FormatInt(time.Now().UnixMilli(), 10)
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/fingerprint.service/v1/music_trackid_mulit",
		Method: http.MethodPost,
		Params: map[string]string{
			"fpid":              fpid,
			"area_code":         "1",
			"include_unpublish": "1",
			"useid":             strconv.FormatUint(id.UserID, 10),
			"multi_result":      "1",
		},
		Body: pcm,
		Headers: map[string]string{
			"content-type": "application/octet-stream",
			"user-agent":   "KuGou/11490 (Android)",
			"kg-rc":        "1",
			"kg-thash":     "5d816a0",
			"kg-rec":       "1",
			"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
		},
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
