// Package comment_count 实现评论数端点（上游 module/comment_count.rs）。
package comment_count

import (
	"context"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpCommentCount, SnakeName: "comment_count",
		Upstream: "module/comment_count.rs", OriginHint: "sum.comment.service",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "comment_count 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ Hash string }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 comment_count.rs:25-38：Origin=SumComment（web 签名）+ x-router。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*uint64, error) {
	if q.Hash == "" {
		return nil, apierr.New(apierr.KindInput, "歌曲 hash 无效")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginSumComment,
		Path:   "/index.php",
		Router: "sum.comment.service.kugou.com",
		Method: http.MethodGet,
		Params: map[string]string{
			"r":    "comments/getcommentsnum",
			"code": "fc4be23b4e972707f36b8a828a93ba8a",
			"hash": q.Hash,
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw, q.Hash)
}
