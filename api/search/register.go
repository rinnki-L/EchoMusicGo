package search

import (
	"context"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

// 将现有搜索端点接入统一注册表。这是架构骨架阶段的轻量接入；
// 完整四件套（wire/convert/execute 分离）在后续端点搬迁批次统一做。
func init() {
	api.Register(api.Entry{
		Op:         api.OpSearch,
		SnakeName:  "search",
		Upstream:   "module/search.rs",
		OriginHint: "gateway",
		NewQuery:   func() any { return &SearchQuery{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*SearchQuery)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "search 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}
