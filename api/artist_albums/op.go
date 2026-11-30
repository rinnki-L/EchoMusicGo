// Package artist_albums 实现歌手专辑端点（上游 module/artist_albums.rs）。
package artist_albums

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpArtistAlbums, SnakeName: "artist_albums",
		Upstream: "module/artist_albums.rs", OriginHint: "openapi.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_albums 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 artist_albums.rs:43-62（page=1、page_size=30、sort="hot"）。
type Query struct {
	ID       uint64
	Page     uint32
	PageSize uint32
	Sort     string
}

const (
	firstPage       uint32 = 1
	defaultPageSize uint32 = 30
	defaultSort            = "hot"
)

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 是纯函数，保持上游 json! 宏的键序（serde_json 默认 BTreeMap）。
func buildBody(id uint64, page, pageSize uint32, sort int) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"author_id": id,
		"pagesize":  pageSize,
		"page":      page,
		"sort":      sort,
		"category":  1,
		"area_code": "all",
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 artist_albums.rs:102-139。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.Page[domain.AlbumSummary], error) {
	if q.Page == 0 {
		q.Page = firstPage
	}
	if q.PageSize == 0 {
		q.PageSize = defaultPageSize
	}
	if q.Sort == "" {
		q.Sort = defaultSort
	}
	if q.ID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌手专辑分页参数无效")
	}
	if err := apivalidate.Page(q.Page, q.PageSize, 1, 100); err != nil {
		return nil, err
	}
	sort, ok := map[string]int{"hot": 3, "new": 1}[q.Sort]
	if !ok {
		return nil, apierr.New(apierr.KindInput, "歌手专辑排序无效")
	}
	body, err := buildBody(q.ID, q.Page, q.PageSize, sort)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin:  apiutil.OriginGateway,
		Path:    "/kmr/v1/author/albums",
		Router:  "openapi.kugou.com",
		Method:  http.MethodPost,
		Body:    body,
		Headers: map[string]string{"kg-tid": "36"},
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw, q.Page, q.PageSize)
}
