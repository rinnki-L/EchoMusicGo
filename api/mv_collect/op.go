// Package mv_collect 对应上游 crates/echo-api/src/module/mv_collect.rs：
// 收藏一个 MV。云收藏（VideoCollect origin）走 playlist AES 信封 + RSA portrait，
// 无 Android 签名；query 带 token/userid（VideoCollect 例外）。
package mv_collect

import (
	"context"
	"net/http"
	"time"

	"probe/api"
	"probe/api/videokit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpMvCollect,
		SnakeName:  "mv_collect",
		Upstream:   "module/mv_collect.rs",
		OriginHint: "collectservice.kugou.com /v1/collect",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "mv_collect 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "mv_collect 缺少云传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 mv_collect.rs:8-11。
type Query struct {
	ID uint64
}

// Client 需要 RequestCloud（apiutil.Client 天然满足）。
type Client interface {
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 测试缝。
var (
	newEnvelope = apiutil.NewPlaylistEnvelope
	newTHash    = videokit.RandomTHash
	nowSeconds  = func() uint64 { return uint64(time.Now().Unix()) }
)

// Execute 对齐 mv_collect.rs:38-73。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Ack, error) {
	if id.UserID == 0 || q.ID == 0 {
		return nil, apierr.New(apierr.KindInput, "请先登录并选择有效视频")
	}
	now := nowSeconds()
	envelope, err := newEnvelope(map[string]any{
		"ctype": 2,
		"data":  []map[string]any{{"obj_id": q.ID}},
	}, id.UserID, id.Token)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	thash, terr := newTHash()
	if terr != nil {
		return nil, apierr.Coerce(terr)
	}
	raw, rerr := client.RequestCloud(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginVideoCollect,
		Path:   "/v1/collect",
		Method: http.MethodPost,
		Params: videokit.CollectParams(id, now, videokit.UpperASCII(envelope.Portrait)),
		Body:   envelope.Body,
		Headers: map[string]string{
			"User-Agent":   "Android9-1070-${clientver}-18-0-MV/Care-wifi",
			"KG-THash":     thash,
			"Content-Type": "application/json",
		},
	})
	if rerr != nil {
		return nil, apierr.Coerce(rerr)
	}
	plain, derr := videokit.DecryptResponse(envelope, raw)
	if derr != nil {
		return nil, apierr.Coerce(derr)
	}
	return Convert(plain)
}
