// Package artist_lists 实现歌手分类目录端点（上游 module/artist_lists.rs）。
package artist_lists

import (
	"context"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpArtistLists, SnakeName: "artist_lists",
		Upstream: "module/artist_lists.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_lists 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 artist_lists.rs:12-18（三个字段均必填）。
type Query struct {
	Sex      uint32
	Category uint32
	Musician uint32
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 artist_lists.rs:227-249。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Directory, error) {
	if q.Sex > 3 || q.Category > 8 || (q.Musician != 0 && q.Musician != 3) {
		return nil, apierr.New(apierr.KindInput, "歌手分类无效")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/ocean/v6/singer/list",
		Method: http.MethodGet,
		Params: map[string]string{
			"musician": strconv.FormatUint(uint64(q.Musician), 10),
			"sextype":  strconv.FormatUint(uint64(q.Sex), 10),
			"showtype": "2",
			"type":     strconv.FormatUint(uint64(q.Category), 10),
			"hotsize":  "100",
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
