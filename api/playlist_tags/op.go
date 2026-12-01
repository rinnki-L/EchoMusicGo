// Package playlist_tags 实现歌单分类标签端点（上游 module/playlist_tags.rs）。
package playlist_tags

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistTags,
		SnakeName:  "playlist_tags",
		Upstream:   "module/playlist_tags.rs",
		OriginHint: "gateway.kugou.com /pubsongs/v1/get_tags_by_type",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_tags 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 playlist_tags.rs:80-95：无入参（固定 collection 标签）。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 运行期注册表传入的是 *apiutil.Client。
var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 playlist_tags.rs:80-95：POST /pubsongs/v1/get_tags_by_type，
// body 固定 {"tag_type":"collection","tag_id":0,"source":3}，无账号要求。
func Execute(ctx context.Context, client Client, id apiutil.Identity, _ Query) ([]Category, error) {
	body, err := json.Marshal(map[string]any{"tag_type": "collection", "tag_id": 0, "source": 3})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/pubsongs/v1/get_tags_by_type",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
