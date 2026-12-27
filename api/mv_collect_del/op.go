// Package mv_collect_del 对应上游 crates/echo-api/src/module/mv_collect_del.rs：
// 取消收藏一个 MV。传输与 mv_collect 相同，仅路径与 UA 不同。
package mv_collect_del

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
		Op:         api.OpMvCollectDel,
		SnakeName:  "mv_collect_del",
		Upstream:   "module/mv_collect_del.rs",
		OriginHint: "collectservice.kugou.com /v1/cancel_collect",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "mv_collect_del 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "mv_collect_del 缺少云传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 mv_collect_del.rs:8-11。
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

// Execute 对齐 mv_collect_del.rs:38-73。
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
		Path:   "/v1/cancel_collect",
		Method: http.MethodPost,
		Params: videokit.CollectParams(id, now, videokit.UpperASCII(envelope.Portrait)),
		Body:   envelope.Body,
		Headers: map[string]string{
			"User-Agent":   "Android9-1070-${clientver}-18-0-MV/UnCare-wifi",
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
