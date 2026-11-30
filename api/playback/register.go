package playback

import (
	"context"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

// 将现有播放取址端点接入统一注册表。轻量接入，完整四件套重构在后续批次。
func init() {
	api.Register(api.Entry{
		Op:         api.OpSongUrlAuthMerge,
		SnakeName:  "song_url_auth_merge",
		Upstream:   "module/song_url_auth_merge.rs",
		OriginHint: "gateway+tracker",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playback 查询类型不匹配")
			}
			return Resolve(ctx, c, id, *query)
		},
	})
}
